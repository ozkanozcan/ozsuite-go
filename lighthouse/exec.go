package lighthouse

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime/debug"

	"github.com/vektah/gqlparser/v2/ast"
)

// The executor runs a validated operation breadth-first and batched: a field is resolved for every
// parent object of its level in one call, so a relation directive loads the children of all
// parents with one query. After a field is resolved for all parents, the objects it returned are
// executed together as the next level.

// execution is the state of one operation.
type execution struct {
	s    *Server
	ctx  context.Context
	doc  *ast.QueryDocument
	op   *ast.OperationDefinition
	vars map[string]any

	errs     []*Error
	data     *omap
	dataNull bool
	// introspection caches __Type objects by name for this request.
	introspection *introspector
}

// objNode is an object value being executed: its source value, concrete type and output object.
type objNode struct {
	value  any
	typ    *ast.Definition
	out    *omap
	path   []any
	parent *objNode
	dead   bool
	// nullify replaces the object by null in its parent, propagating to the nearest nullable
	// position.
	nullify func()
}

func (n *objNode) isDead() bool {
	for node := n; node != nil; node = node.parent {
		if node.dead {
			return true
		}
	}
	return false
}

// position is where a completed value goes.
type position struct {
	assign  func(value any)
	nonNull bool
	// bubble nullifies the enclosing position; it is used when this position is non-null.
	bubble func()
}

func (p position) null() {
	if p.nonNull {
		p.bubble()
		return
	}
	p.assign(nil)
}

func appendPath(path []any, segment any) []any {
	out := make([]any, len(path)+1)
	copy(out, path)
	out[len(path)] = segment
	return out
}

func locationsOf(fields []*ast.Field) []Location {
	if len(fields) == 0 || fields[0].Position == nil {
		return nil
	}
	return []Location{{Line: fields[0].Position.Line, Column: fields[0].Position.Column}}
}

func (e *execution) addError(err error, path []any, fields []*ast.Field) {
	e.errs = append(e.errs, toGraphQLError(err, path, locationsOf(fields), e.s.cfg.Debug))
}

// run executes the operation on its root type.
func (e *execution) run(root *ast.Definition) {
	e.data = newOmap(len(e.op.SelectionSet))
	node := &objNode{typ: root, out: e.data}
	node.nullify = func() {
		node.dead = true
		e.dataNull = true
	}
	e.executeObjects([]*objNode{node}, e.op.SelectionSet)
}

// executeObjects executes a selection set on objects of one level, grouped by concrete type.
func (e *execution) executeObjects(nodes []*objNode, selection ast.SelectionSet) {
	var order []*ast.Definition
	groups := map[*ast.Definition][]*objNode{}
	for _, node := range nodes {
		if _, seen := groups[node.typ]; !seen {
			order = append(order, node.typ)
		}
		groups[node.typ] = append(groups[node.typ], node)
	}
	for _, typ := range order {
		for _, field := range e.collectFields(typ, selection) {
			live := groups[typ][:0:0]
			for _, node := range groups[typ] {
				if !node.isDead() {
					live = append(live, node)
				}
			}
			if len(live) == 0 {
				break
			}
			e.executeField(typ, live, field)
		}
	}
}

// executeField resolves one response key for a group of objects of the same type, completes the
// values and executes the returned objects as the next level.
func (e *execution) executeField(typ *ast.Definition, nodes []*objNode, cf collectedField) {
	name := cf.fields[0].Name
	if name == "__typename" {
		for _, node := range nodes {
			node.out.set(cf.key, typ.Name)
		}
		return
	}
	def := typ.Fields.ForName(name)
	if def == nil {
		for _, node := range nodes {
			node.out.set(cf.key, nil)
		}
		return
	}

	args := e.coerceArguments(def.Arguments, cf.fields[0].Arguments)
	values, errs := e.resolveField(typ, def, nodes, args, cf)

	var pending []*objNode
	for i, node := range nodes {
		node := node
		key := cf.key
		path := appendPath(node.path, key)
		pos := position{
			assign:  func(v any) { node.out.set(key, v) },
			nonNull: def.Type.NonNull,
			bubble:  node.nullify,
		}
		if errs != nil && errs[i] != nil {
			node.out.set(key, nil)
			e.addError(errs[i], path, cf.fields)
			pos.null()
			continue
		}
		var value any
		if i < len(values) {
			value = values[i]
		}
		e.complete(def.Type, typ, def, cf.fields, value, path, pos, node, &pending)
	}
	if len(pending) > 0 {
		e.executeObjects(pending, mergeSelections(cf.fields))
	}
}

// resolveField runs the field's plan (or the default attribute resolver) for every node.
func (e *execution) resolveField(typ *ast.Definition, def *ast.FieldDefinition, nodes []*objNode, args Row, cf collectedField) (values []any, errs []error) {
	parents := make([]any, len(nodes))
	for i, node := range nodes {
		parents[i] = node.value
	}

	if typ == e.s.schema.Query && (def.Name == "__schema" || def.Name == "__type") {
		return e.resolveIntrospection(def.Name, args, len(nodes))
	}

	plan := e.s.plans[typ.Name+"."+def.Name]
	if plan == nil || plan.simple() {
		attr := def.Name
		if plan != nil {
			attr = plan.attribute
		}
		return defaultResolve(parents, attr, args)
	}

	call := &fieldCall{
		ctx:     e.ctx,
		e:       e,
		plan:    plan,
		fields:  cf.fields,
		parents: parents,
		raw:     args,
		path:    appendPath(nodes[0].path, cf.key),
	}

	defer func() {
		if p := recover(); p != nil {
			err := fmt.Errorf("panic in %s: %v\n%s", plan.reference(), p, debug.Stack())
			values, errs = nil, failAll(len(nodes), err)
		}
	}()

	if typ == e.s.schema.Mutation && !e.s.cfg.DisableTransactionalMutations {
		if tx, ok := DataSourceFrom(e.ctx).(Transactor); ok {
			errRollback := errors.New("lighthouse: rolled back")
			txErr := tx.Transaction(e.ctx, func(ctx context.Context, ds DataSource) error {
				call.ctx = WithDataSource(ctx, ds)
				values, errs = plan.execute(call)
				for _, err := range errs {
					if err != nil {
						return errRollback
					}
				}
				return nil
			})
			if txErr != nil && !errors.Is(txErr, errRollback) {
				return nil, failAll(len(nodes), txErr)
			}
			return values, errs
		}
	}
	return plan.execute(call)
}

// defaultResolve reads an attribute of every parent.
func defaultResolve(parents []any, attr string, args Row) ([]any, []error) {
	values := make([]any, len(parents))
	var errs []error
	for i, parent := range parents {
		value, _ := attribute(parent, attr)
		if lazy, ok := value.(lazyValue); ok {
			v, err := lazy(args)
			if err != nil {
				if errs == nil {
					errs = make([]error, len(parents))
				}
				errs[i] = err
				continue
			}
			value = v
		}
		values[i] = value
	}
	return values, errs
}

// failAll returns err for every one of n parents.
func failAll(n int, err error) []error {
	errs := make([]error, n)
	for i := range errs {
		errs[i] = err
	}
	return errs
}

// isNil reports whether a value is nil or a nil pointer, map, slice or interface.
func isNil(value any) bool {
	if value == nil {
		return true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func:
		return rv.IsNil()
	}
	return false
}

// complete writes a resolved value of type t into pos: leaves are serialized, lists completed item
// by item and objects queued for the next level.
func (e *execution) complete(t *ast.Type, parent *ast.Definition, def *ast.FieldDefinition, fields []*ast.Field, value any, path []any, pos position, node *objNode, pending *[]*objNode) {
	if isNil(value) {
		if t.NonNull {
			e.addError(gqlErrorf("Cannot return null for non-nullable field %s.%s.", parent.Name, def.Name), path, fields)
		}
		pos.null()
		return
	}

	if t.Elem != nil {
		items, ok := listItems(value)
		if !ok {
			e.addError(gqlErrorf("Expected Iterable, but did not find one for field %s.%s.", parent.Name, def.Name), path, fields)
			pos.null()
			return
		}
		out := make([]any, len(items))
		pos.assign(out)
		for i, item := range items {
			i := i
			itemPos := position{
				assign:  func(v any) { out[i] = v },
				nonNull: t.Elem.NonNull,
				bubble:  pos.null,
			}
			e.complete(t.Elem, parent, def, fields, item, appendPath(path, i), itemPos, node, pending)
		}
		return
	}

	named := e.s.schema.Types[t.NamedType]
	if named == nil {
		pos.assign(nil)
		return
	}
	switch named.Kind {
	case ast.Scalar, ast.Enum:
		serialized, err := e.s.serialize(named, value)
		if err != nil {
			e.addError(err, path, fields)
			pos.null()
			return
		}
		pos.assign(serialized)
	default:
		objType, err := e.s.concreteType(named, value)
		if err != nil {
			e.addError(err, path, fields)
			pos.null()
			return
		}
		child := &objNode{value: value, typ: objType, out: newOmap(4), path: path, parent: node}
		child.nullify = func() {
			child.dead = true
			pos.null()
		}
		pos.assign(child.out)
		*pending = append(*pending, child)
	}
}

// listItems returns the items of a slice or array value.
func listItems(value any) ([]any, bool) {
	switch v := value.(type) {
	case []any:
		return v, true
	case []Row:
		out := make([]any, len(v))
		for i, row := range v {
			out[i] = row
		}
		return out, true
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := range out {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}

// concreteType finds the object type of a value of an interface or union.
func (s *Server) concreteType(named *ast.Definition, value any) (*ast.Definition, error) {
	if named.Kind == ast.Object {
		return named, nil
	}
	var name string
	if resolve, ok := s.typeResolvers[named.Name]; ok {
		name = resolve(value)
	}
	if name == "" {
		if typename, ok := attribute(value, "__typename"); ok {
			name, _ = typename.(string)
		}
	}
	if name == "" {
		if possible := s.schema.GetPossibleTypes(named); len(possible) == 1 {
			return possible[0], nil
		}
		return nil, gqlErrorf("Abstract type %s must resolve to an Object type at runtime. Register a type resolver or return a __typename attribute.", named.Name)
	}
	objType := s.schema.Types[name]
	if objType == nil || objType.Kind != ast.Object {
		return nil, gqlErrorf("Abstract type %s must resolve to an Object type at runtime, got %q.", named.Name, name)
	}
	for _, possible := range s.schema.GetPossibleTypes(named) {
		if possible == objType {
			return objType, nil
		}
	}
	return nil, gqlErrorf("Runtime Object type %q is not a possible type for %q.", name, named.Name)
}
