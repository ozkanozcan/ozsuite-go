package lighthouse

import (
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
)

// analyze applies the security settings to an operation before it runs: the introspection switch
// and the depth and complexity limits, with the messages of graphql-php's rules that Lighthouse
// uses.
func (s *Server) analyze(doc *ast.QueryDocument, op *ast.OperationDefinition, variables map[string]any) []*Error {
	a := &analyzer{s: s, doc: doc, vars: variables}
	var errs []*Error
	if s.cfg.DisableIntrospection {
		if field := a.introspectionField(op.SelectionSet, map[string]bool{}); field != nil {
			errs = append(errs, &Error{
				Message:   "GraphQL introspection is not allowed, but the query contained __schema or __type",
				Locations: locationsOf([]*ast.Field{field}),
			})
		}
	}
	if max := s.cfg.MaxQueryDepth; max > 0 {
		if depth := a.depth(op.SelectionSet, 0, 0, map[string]bool{}); depth > max {
			errs = append(errs, &Error{Message: fmt.Sprintf("Max query depth should be %d but got %d.", max, depth)})
		}
	}
	if max := s.cfg.MaxQueryComplexity; max > 0 {
		root := s.schema.Query
		if op.Operation == ast.Mutation {
			root = s.schema.Mutation
		}
		if complexity := a.complexity(op.SelectionSet, root, 0); complexity > max {
			errs = append(errs, &Error{Message: fmt.Sprintf("Max query complexity should be %d but got %d.", max, complexity)})
		}
	}
	return errs
}

type analyzer struct {
	s    *Server
	doc  *ast.QueryDocument
	vars map[string]any
}

func (a *analyzer) fragment(name string) *ast.FragmentDefinition {
	return a.doc.Fragments.ForName(name)
}

func (a *analyzer) introspectionField(set ast.SelectionSet, seen map[string]bool) *ast.Field {
	for _, sel := range set {
		switch s := sel.(type) {
		case *ast.Field:
			if s.Name == "__schema" || s.Name == "__type" {
				return s
			}
			if found := a.introspectionField(s.SelectionSet, seen); found != nil {
				return found
			}
		case *ast.InlineFragment:
			if found := a.introspectionField(s.SelectionSet, seen); found != nil {
				return found
			}
		case *ast.FragmentSpread:
			if seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			if f := a.fragment(s.Name); f != nil {
				if found := a.introspectionField(f.SelectionSet, seen); found != nil {
					return found
				}
			}
		}
	}
	return nil
}

// depth computes the query depth like graphql-php's QueryDepth rule: the number of nested levels
// of fields that have sub-selections, counting from 0 at the root.
func (a *analyzer) depth(set ast.SelectionSet, depth, max int, seen map[string]bool) int {
	for _, sel := range set {
		switch s := sel.(type) {
		case *ast.Field:
			if len(s.SelectionSet) > 0 {
				if depth > max {
					max = depth
				}
				max = a.depth(s.SelectionSet, depth+1, max, seen)
			}
		case *ast.InlineFragment:
			max = a.depth(s.SelectionSet, depth, max, seen)
		case *ast.FragmentSpread:
			if seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			if f := a.fragment(s.Name); f != nil {
				max = a.depth(f.SelectionSet, depth, max, seen)
			}
			delete(seen, s.Name)
		}
	}
	return max
}

// complexity counts each field as 1 plus its children, and a paginated field as 1 plus its
// children times the page size, like Lighthouse.
func (a *analyzer) complexity(set ast.SelectionSet, parent *ast.Definition, level int) int {
	if level > 64 || parent == nil {
		return 0
	}
	total := 0
	for _, sel := range set {
		switch s := sel.(type) {
		case *ast.Field:
			if !a.included(s.Directives) {
				continue
			}
			var child *ast.Definition
			var def *ast.FieldDefinition
			if parent.Fields != nil {
				def = parent.Fields.ForName(s.Name)
			}
			if def != nil {
				child = a.s.schema.Types[def.Type.Name()]
			}
			children := a.complexity(s.SelectionSet, child, level+1)
			if def != nil {
				if d := def.Directives.ForName("complexity"); d != nil {
					name, _ := dirString(d, "resolver")
					if fn, ok := lookupByName(a.s.complexities, name); ok {
						total += fn(children, a.arguments(s, def))
						continue
					}
				}
				if p := a.s.info.paginated[parent.Name+"."+s.Name]; p != nil {
					first := a.firstArgument(s, def)
					total += 1 + children*first
					continue
				}
			}
			total += 1 + children
		case *ast.InlineFragment:
			target := parent
			if s.TypeCondition != "" {
				target = a.s.schema.Types[s.TypeCondition]
			}
			total += a.complexity(s.SelectionSet, target, level+1)
		case *ast.FragmentSpread:
			if f := a.fragment(s.Name); f != nil {
				total += a.complexity(f.SelectionSet, a.s.schema.Types[f.TypeCondition], level+1)
			}
		}
	}
	return total
}

func (a *analyzer) firstArgument(field *ast.Field, def *ast.FieldDefinition) int {
	if arg := field.Arguments.ForName("first"); arg != nil {
		value, _ := arg.Value.Value(a.vars)
		if i, ok := toInt64(value); ok && i > 0 {
			return int(i)
		}
	}
	if argDef := def.Arguments.ForName("first"); argDef != nil && argDef.DefaultValue != nil {
		value, _ := argDef.DefaultValue.Value(nil)
		if i, ok := toInt64(value); ok && i > 0 {
			return int(i)
		}
	}
	return 1
}

func (a *analyzer) included(directives ast.DirectiveList) bool {
	for _, d := range directives {
		if d.Name != "skip" && d.Name != "include" {
			continue
		}
		arg := d.Arguments.ForName("if")
		if arg == nil {
			continue
		}
		value, _ := arg.Value.Value(a.vars)
		flag, _ := value.(bool)
		if (d.Name == "skip" && flag) || (d.Name == "include" && !flag) {
			return false
		}
	}
	return true
}

// arguments evaluates the arguments of a field in the query with the variables and defaults.
func (a *analyzer) arguments(field *ast.Field, def *ast.FieldDefinition) map[string]any {
	out := map[string]any{}
	for _, argDef := range def.Arguments {
		if arg := field.Arguments.ForName(argDef.Name); arg != nil && arg.Value != nil {
			if value, err := arg.Value.Value(a.vars); err == nil {
				out[argDef.Name] = a.s.coerceInput(value, argDef.Type)
				continue
			}
		}
		if argDef.DefaultValue != nil {
			if value, err := argDef.DefaultValue.Value(nil); err == nil {
				out[argDef.Name] = a.s.coerceInput(value, argDef.Type)
			}
		}
	}
	return out
}
