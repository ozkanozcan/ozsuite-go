package lighthouse

import (
	"fmt"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// modelRef is the model a type maps to: its class name, table and key column.
type modelRef struct {
	name  string
	table string
	key   string
	// deletedAt is the soft delete column; empty when the model does not soft delete.
	deletedAt string
}

// modelByClass maps a model class (or type) name to its table and key.
func (s *Server) modelByClass(class string) modelRef {
	base := classBasename(class)
	info, ok := s.models[class]
	if !ok {
		info, ok = s.models[base]
	}
	deletedAt := s.softDeletes[class]
	if deletedAt == "" {
		deletedAt = s.softDeletes[base]
	}
	if !ok {
		return modelRef{name: base, table: TableFor(base), key: "id", deletedAt: deletedAt}
	}
	return modelRef{name: base, table: info.table, key: info.key, deletedAt: deletedAt}
}

// modelForType maps a type to its model, honoring @model(class:, table:) on the type.
func (s *Server) modelForType(typeName string) modelRef {
	def := s.schema.Types[typeName]
	var d *ast.Directive
	if def != nil {
		d = def.Directives.ForName("model")
	}
	model := s.modelByClass(dirStringOr(d, "class", typeName))
	if table, ok := dirString(d, "table"); ok {
		model.table = table
	}
	return model
}

// resolveFunc resolves a field for every parent of a call and returns one value per parent. errs
// is nil or has one entry per parent.
type resolveFunc func(c *fieldCall) (values []any, errs []error)

// middleware wraps the resolver of a field.
type middleware func(c *fieldCall, next resolveFunc) ([]any, []error)

// fieldPlan is everything a field needs at run time, decided once when the schema is built.
type fieldPlan struct {
	server *Server
	typ    *ast.Definition
	def    *ast.FieldDefinition

	// resolver resolves the field; resolverDirective names the directive that set it.
	resolver          resolveFunc
	resolverDirective string
	// guards run before the arguments are processed (@guard).
	guards []middleware
	// middleware runs after the arguments are processed, around the resolver.
	middleware []middleware

	// args plans the field's arguments.
	args []*valuePlan
	// hasRules is set when an argument or nested input field has @rules.
	hasRules bool
	// injects are the @inject(context:, name:) pairs.
	injects [][2]string

	// model is the model that query and mutation resolvers work on.
	model modelRef
	// returnType is the GraphQL type the resolver returns rows of (the node type when paginated).
	returnType string
	// pagination is set for paginated fields.
	pagination *pagination
	// fieldConditions and fieldOrders are query constraints that directives on the field add.
	fieldConditions []Condition
	fieldOrders     []Order
	// scopes are the scopes named in directive arguments.
	scopes []string
	// builder is a registered query builder.
	builder BuilderFunc
	// attribute is the parent attribute the default resolver reads (@rename changes it).
	attribute string
	// write marks resolvers that change data.
	write bool
	// trim trims every string argument (@trim on the field).
	trim bool
	// guarded is set once a @guard applies, so a type's @guard does not repeat a field's.
	guarded bool
	// emptyToNull turns empty strings of every argument into null (@convertEmptyStringsToNull).
	emptyToNull bool
	// validator is the @validator of the field.
	validator *ValidatorClass
	// fieldBuilders change the query of the field (@builder on the field, @whereAuth).
	fieldBuilders []func(q *Query)
}

func (p *fieldPlan) reference() string { return p.typ.Name + "." + p.def.Name }

// simple reports whether the field only reads an attribute of its parent.
func (p *fieldPlan) simple() bool {
	return p.resolver == nil && len(p.guards) == 0 && len(p.middleware) == 0 && len(p.injects) == 0
}

// fieldBuilder is what a directive's field hook uses to configure a field.
type fieldBuilder struct {
	s      *Server
	plan   *fieldPlan
	site   site
	onType bool
}

func (b *fieldBuilder) errorf(format string, args ...any) error {
	return fmt.Errorf("lighthouse: %s: %s", b.site, fmt.Sprintf(format, args...))
}

// setResolver sets the field's resolver. A field has at most one resolver directive.
func (b *fieldBuilder) setResolver(directive string, r resolveFunc) error {
	if b.plan.resolver != nil {
		return b.errorf("a field can have only one resolver directive, found @%s and @%s", b.plan.resolverDirective, directive)
	}
	b.plan.resolver = r
	b.plan.resolverDirective = directive
	return nil
}

// guard adds middleware that runs before the arguments are processed.
func (b *fieldBuilder) guard(m middleware) { b.plan.guards = append(b.plan.guards, m) }

// use adds middleware that runs after the arguments are processed.
func (b *fieldBuilder) use(m middleware) { b.plan.middleware = append(b.plan.middleware, m) }

// scopesFrom records the scopes: [...] argument of a directive and checks they are registered.
func (b *fieldBuilder) scopesFrom(d *ast.Directive) error {
	names, _ := dirStrings(d, "scopes")
	for _, name := range names {
		if _, ok := b.s.scopes[b.plan.model.name+"."+name]; !ok {
			return b.errorf("no scope [%s] is registered for the model [%s]", name, b.plan.model.name)
		}
		b.plan.scopes = append(b.plan.scopes, name)
	}
	return nil
}

// builderFrom records the builder: "..." argument of a directive and checks it is registered.
func (b *fieldBuilder) builderFrom(d *ast.Directive) error {
	name, ok := dirString(d, "builder")
	if !ok {
		return nil
	}
	fn, found := lookupByName(b.s.builders, name)
	if !found {
		return b.errorf("no builder [%s] is registered", name)
	}
	b.plan.builder = fn
	return nil
}

// plan builds the plans of every field of every object type.
func (s *Server) plan() error {
	s.plans = map[string]*fieldPlan{}
	s.inputs = map[string]*inputPlan{}
	for _, name := range s.info.order {
		def := s.schema.Types[name]
		if def == nil || def.Kind != ast.Object {
			continue
		}
		for _, field := range def.Fields {
			if strings.HasPrefix(field.Name, "__") {
				continue
			}
			p, err := s.planField(def, field)
			if err != nil {
				return err
			}
			s.plans[def.Name+"."+field.Name] = p
		}
	}
	return nil
}

func (s *Server) planField(def *ast.Definition, field *ast.FieldDefinition) (*fieldPlan, error) {
	p := &fieldPlan{
		server:     s,
		typ:        def,
		def:        field,
		returnType: field.Type.Name(),
		pagination: s.info.paginated[def.Name+"."+field.Name],
		attribute:  field.Name,
	}
	if p.pagination != nil {
		p.returnType = p.pagination.node
	}

	// The model: a model argument of any directive, otherwise the returned type's model.
	p.model = s.modelForType(p.returnType)
	for _, d := range field.Directives {
		if class, ok := dirString(d, "model"); ok {
			p.model = s.modelByClass(class)
			break
		}
	}

	args, hasRules, err := s.planValues(field.Arguments, site{typ: def, field: field})
	if err != nil {
		return nil, err
	}
	p.args, p.hasRules = args, hasRules

	b := &fieldBuilder{s: s, plan: p, site: site{typ: def, field: field}}
	for _, d := range field.Directives {
		spec := lookupDirective(d.Name)
		if spec == nil || spec.field == nil {
			continue
		}
		if err := spec.field(b, d); err != nil {
			return nil, err
		}
	}
	if p.resolver == nil && def == s.schema.Query && field.Name == "node" && len(s.info.nodes) > 0 {
		resolve, err := s.nodeResolver()
		if err != nil {
			return nil, err
		}
		if err := b.setResolver("node", resolve); err != nil {
			return nil, err
		}
	}
	b.onType = true
	for _, d := range def.Directives {
		spec := lookupDirective(d.Name)
		if spec == nil || spec.field == nil || !spec.onType {
			continue
		}
		if err := spec.field(b, d); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// valuePlan plans one argument or input field.
type valuePlan struct {
	name       string
	typ        *ast.Type
	directives []boundDirective
	// input is set when the named type is an input object.
	input *inputPlan
	// enum is set when the named type is an enum.
	enum *enumValues
	// scalar is set for custom scalars with a registered parser.
	scalar *Scalar
	// validator is the @validator of the argument or input field.
	validator *ValidatorClass
}

// boundDirective is a directive on an argument with its registered implementation.
type boundDirective struct {
	spec *directive
	d    *ast.Directive
}

// inputPlan plans the fields of an input object type.
type inputPlan struct {
	name     string
	fields   []*valuePlan
	hasRules bool
	// validator is the @validator of the input object type.
	validator *ValidatorClass
}

// has reports whether the value carries the directive.
func (v *valuePlan) has(name string) bool {
	for _, bd := range v.directives {
		if bd.d.Name == name {
			return true
		}
	}
	return false
}

// directive returns the first directive with the name.
func (v *valuePlan) directive(name string) *ast.Directive {
	for _, bd := range v.directives {
		if bd.d.Name == name {
			return bd.d
		}
	}
	return nil
}

func (s *Server) planValues(defs any, at site) ([]*valuePlan, bool, error) {
	type valueDef struct {
		name       string
		typ        *ast.Type
		directives ast.DirectiveList
	}
	var list []valueDef
	switch d := defs.(type) {
	case ast.ArgumentDefinitionList:
		for _, arg := range d {
			list = append(list, valueDef{arg.Name, arg.Type, arg.Directives})
		}
	case ast.FieldList:
		for _, field := range d {
			list = append(list, valueDef{field.Name, field.Type, field.Directives})
		}
	}

	var plans []*valuePlan
	hasRules := false
	for _, def := range list {
		vp := &valuePlan{name: def.name, typ: def.typ}
		for _, d := range def.directives {
			spec := lookupDirective(d.Name)
			if spec == nil {
				continue
			}
			if spec.check != nil {
				if err := spec.check(d); err != nil {
					return nil, false, fmt.Errorf("lighthouse: %s(%s:): %w", at, def.name, err)
				}
			}
			if spec.rules != nil {
				if _, err := spec.rules(d); err != nil {
					return nil, false, fmt.Errorf("lighthouse: %s(%s:): %w", at, def.name, err)
				}
				hasRules = true
			}
			if d.Name == "validator" {
				v, err := s.validatorFor(d, def.typ.Name()+"Validator")
				if err != nil {
					return nil, false, fmt.Errorf("lighthouse: %s(%s:): %w", at, def.name, err)
				}
				vp.validator = v
				hasRules = true
			}
			vp.directives = append(vp.directives, boundDirective{spec: spec, d: d})
		}
		named := s.schema.Types[def.typ.Name()]
		if named != nil {
			switch named.Kind {
			case ast.InputObject:
				input, err := s.planInput(named)
				if err != nil {
					return nil, false, err
				}
				vp.input = input
				hasRules = hasRules || input.hasRules
			case ast.Enum:
				vp.enum = s.info.enums[named.Name]
			case ast.Scalar:
				if scalar, ok := s.scalarFor(named); ok && scalar.ParseValue != nil {
					vp.scalar = &scalar
				}
			}
		}
		plans = append(plans, vp)
	}
	return plans, hasRules, nil
}

// planInput plans an input object type once; recursive types refer to the same plan.
func (s *Server) planInput(def *ast.Definition) (*inputPlan, error) {
	if found, ok := s.inputs[def.Name]; ok {
		return found, nil
	}
	input := &inputPlan{name: def.Name}
	s.inputs[def.Name] = input
	fields, hasRules, err := s.planValues(def.Fields, site{typ: def})
	if err != nil {
		return nil, err
	}
	input.fields, input.hasRules = fields, hasRules
	if d := def.Directives.ForName("validator"); d != nil {
		v, err := s.validatorFor(d, def.Name+"Validator")
		if err != nil {
			return nil, fmt.Errorf("lighthouse: input [%s]: %w", def.Name, err)
		}
		input.validator = v
		input.hasRules = true
	}
	return input, nil
}

// validatorFor finds the registered ValidatorClass of a @validator directive: its class, or the
// default name.
func (s *Server) validatorFor(d *ast.Directive, fallback string) (*ValidatorClass, error) {
	name := dirStringOr(d, "class", fallback)
	v, ok := lookupByName(s.validators, name)
	if !ok {
		return nil, fmt.Errorf("no validator class [%s] is registered for @validator", name)
	}
	return &v, nil
}

// scalarFor finds the registered implementation of a custom scalar by its name or its
// @scalar(class: "...") value.
func (s *Server) scalarFor(def *ast.Definition) (Scalar, bool) {
	if d := def.Directives.ForName("scalar"); d != nil {
		if class, ok := dirString(d, "class"); ok {
			if scalar, found := lookupByName(s.scalars, class); found {
				return scalar, true
			}
		}
	}
	scalar, ok := s.scalars[def.Name]
	return scalar, ok
}
