package lighthouse

import (
	"github.com/vektah/gqlparser/v2/ast"
)

// collectedField is one response key with the fields (from fragments and repeats) that share it.
type collectedField struct {
	key    string
	fields []*ast.Field
}

// collectFields flattens a selection set for an object type: it applies @skip and @include,
// follows fragments whose type condition matches and groups fields by response key, in order.
func (e *execution) collectFields(typ *ast.Definition, selection ast.SelectionSet) []collectedField {
	var out []collectedField
	index := map[string]int{}
	visited := map[string]bool{}
	e.collectInto(typ, selection, &out, index, visited)
	return out
}

func (e *execution) collectInto(typ *ast.Definition, selection ast.SelectionSet, out *[]collectedField, index map[string]int, visited map[string]bool) {
	for _, sel := range selection {
		switch s := sel.(type) {
		case *ast.Field:
			if !e.included(s.Directives) {
				continue
			}
			key := s.Alias
			if key == "" {
				key = s.Name
			}
			if i, ok := index[key]; ok {
				(*out)[i].fields = append((*out)[i].fields, s)
				continue
			}
			index[key] = len(*out)
			*out = append(*out, collectedField{key: key, fields: []*ast.Field{s}})
		case *ast.InlineFragment:
			if !e.included(s.Directives) || !e.typeApplies(typ, s.TypeCondition) {
				continue
			}
			e.collectInto(typ, s.SelectionSet, out, index, visited)
		case *ast.FragmentSpread:
			if !e.included(s.Directives) || visited[s.Name] {
				continue
			}
			visited[s.Name] = true
			fragment := s.Definition
			if fragment == nil {
				fragment = e.doc.Fragments.ForName(s.Name)
			}
			if fragment == nil || !e.typeApplies(typ, fragment.TypeCondition) {
				continue
			}
			e.collectInto(typ, fragment.SelectionSet, out, index, visited)
		}
	}
}

// included evaluates @skip(if:) and @include(if:).
func (e *execution) included(directives ast.DirectiveList) bool {
	for _, d := range directives {
		if d.Name != "skip" && d.Name != "include" {
			continue
		}
		arg := d.Arguments.ForName("if")
		if arg == nil {
			continue
		}
		value, _ := e.valueFromAST(arg.Value, ast.NonNullNamedType("Boolean", nil)).(bool)
		if d.Name == "skip" && value {
			return false
		}
		if d.Name == "include" && !value {
			return false
		}
	}
	return true
}

// typeApplies reports whether a fragment with the type condition applies to an object type.
func (e *execution) typeApplies(typ *ast.Definition, condition string) bool {
	if condition == "" || condition == typ.Name {
		return true
	}
	conditionType := e.s.schema.Types[condition]
	if conditionType == nil || !conditionType.IsAbstractType() {
		return false
	}
	for _, possible := range e.s.schema.GetPossibleTypes(conditionType) {
		if possible.Name == typ.Name {
			return true
		}
	}
	return false
}

// mergeSelections joins the sub-selections of fields that share a response key.
func mergeSelections(fields []*ast.Field) ast.SelectionSet {
	if len(fields) == 1 {
		return fields[0].SelectionSet
	}
	var out ast.SelectionSet
	for _, field := range fields {
		out = append(out, field.SelectionSet...)
	}
	return out
}
