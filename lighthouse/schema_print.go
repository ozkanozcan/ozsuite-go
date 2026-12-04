package lighthouse

import (
	"sort"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// PrintSchema prints the client schema as SDL: the types the directives generated included, the
// server-side directives left out. With sort set, types, fields, arguments and enum values are
// sorted by name.
func (s *Server) PrintSchema(sorted bool) string {
	var blocks []string

	if def := s.schemaDefinition(); def != "" {
		blocks = append(blocks, def)
	}

	var directiveNames []string
	for name := range s.info.userDirectives {
		directiveNames = append(directiveNames, name)
	}
	sort.Strings(directiveNames)
	for _, name := range directiveNames {
		if def := s.schema.Directives[name]; def != nil {
			blocks = append(blocks, printDirectiveDefinition(def))
		}
	}

	names := append([]string(nil), s.info.order...)
	if sorted {
		sort.Strings(names)
	}
	for _, name := range names {
		def := s.schema.Types[name]
		if def == nil || def.BuiltIn {
			continue
		}
		blocks = append(blocks, printType(def, sorted))
	}
	return strings.Join(blocks, "\n\n") + "\n"
}

func (s *Server) schemaDefinition() string {
	standard := (s.schema.Query == nil || s.schema.Query.Name == "Query") &&
		(s.schema.Mutation == nil || s.schema.Mutation.Name == "Mutation") &&
		(s.schema.Subscription == nil || s.schema.Subscription.Name == "Subscription")
	if standard {
		return ""
	}
	var b strings.Builder
	b.WriteString("schema {\n")
	if s.schema.Query != nil {
		b.WriteString("  query: " + s.schema.Query.Name + "\n")
	}
	if s.schema.Mutation != nil {
		b.WriteString("  mutation: " + s.schema.Mutation.Name + "\n")
	}
	if s.schema.Subscription != nil {
		b.WriteString("  subscription: " + s.schema.Subscription.Name + "\n")
	}
	b.WriteString("}")
	return b.String()
}

func printDescription(description, indent string, first bool) string {
	if description == "" {
		return ""
	}
	prefix := indent
	if !first && indent != "" {
		prefix = "\n" + indent
	}
	escaped := strings.ReplaceAll(description, `"""`, `\"""`)
	if !strings.Contains(escaped, "\n") {
		return prefix + `"""` + escaped + `"""` + "\n"
	}
	lines := strings.Split(escaped, "\n")
	var b strings.Builder
	b.WriteString(prefix + `"""` + "\n")
	for _, line := range lines {
		if line == "" {
			b.WriteString("\n")
			continue
		}
		b.WriteString(indent + line + "\n")
	}
	b.WriteString(indent + `"""` + "\n")
	return b.String()
}

func printDeprecated(directives ast.DirectiveList) string {
	d := directives.ForName("deprecated")
	if d == nil {
		return ""
	}
	reason, ok := dirString(d, "reason")
	if !ok || reason == "No longer supported" {
		return " @deprecated"
	}
	return " @deprecated(reason: " + printValue(&ast.Value{Kind: ast.StringValue, Raw: reason}) + ")"
}

func printDirectiveDefinition(def *ast.DirectiveDefinition) string {
	var b strings.Builder
	b.WriteString(printDescription(def.Description, "", true))
	b.WriteString("directive @" + def.Name)
	b.WriteString(printArguments(def.Arguments, "", false))
	if def.IsRepeatable {
		b.WriteString(" repeatable")
	}
	locations := make([]string, len(def.Locations))
	for i, loc := range def.Locations {
		locations[i] = string(loc)
	}
	b.WriteString(" on " + strings.Join(locations, " | "))
	return b.String()
}

func printType(def *ast.Definition, sorted bool) string {
	var b strings.Builder
	b.WriteString(printDescription(def.Description, "", true))
	switch def.Kind {
	case ast.Scalar:
		b.WriteString("scalar " + def.Name)
	case ast.Object, ast.Interface:
		keyword := "type "
		if def.Kind == ast.Interface {
			keyword = "interface "
		}
		b.WriteString(keyword + def.Name)
		if len(def.Interfaces) > 0 {
			b.WriteString(" implements " + strings.Join(def.Interfaces, " & "))
		}
		fields := visibleFields(def.Fields)
		if sorted {
			sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
		}
		b.WriteString(" {\n")
		for i, field := range fields {
			b.WriteString(printDescription(field.Description, "  ", i == 0))
			b.WriteString("  " + field.Name + printArguments(field.Arguments, "  ", sorted) + ": " + field.Type.String())
			b.WriteString(printDeprecated(field.Directives) + "\n")
		}
		b.WriteString("}")
	case ast.Union:
		b.WriteString("union " + def.Name + " = " + strings.Join(def.Types, " | "))
	case ast.Enum:
		values := append(ast.EnumValueList(nil), def.EnumValues...)
		if sorted {
			sort.Slice(values, func(i, j int) bool { return values[i].Name < values[j].Name })
		}
		b.WriteString("enum " + def.Name + " {\n")
		for i, value := range values {
			b.WriteString(printDescription(value.Description, "  ", i == 0))
			b.WriteString("  " + value.Name + printDeprecated(value.Directives) + "\n")
		}
		b.WriteString("}")
	case ast.InputObject:
		fields := append(ast.FieldList(nil), def.Fields...)
		if sorted {
			sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
		}
		b.WriteString("input " + def.Name)
		if def.Directives.ForName("oneOf") != nil {
			b.WriteString(" @oneOf")
		}
		b.WriteString(" {\n")
		for i, field := range fields {
			b.WriteString(printDescription(field.Description, "  ", i == 0))
			b.WriteString("  " + field.Name + ": " + field.Type.String())
			if field.DefaultValue != nil {
				b.WriteString(" = " + printValue(field.DefaultValue))
			}
			b.WriteString(printDeprecated(field.Directives) + "\n")
		}
		b.WriteString("}")
	}
	return b.String()
}

func visibleFields(fields ast.FieldList) ast.FieldList {
	out := make(ast.FieldList, 0, len(fields))
	for _, field := range fields {
		if !strings.HasPrefix(field.Name, "__") {
			out = append(out, field)
		}
	}
	return out
}

// printArguments prints an argument list: on one line without descriptions, one per line with them.
func printArguments(args ast.ArgumentDefinitionList, indent string, sorted bool) string {
	if len(args) == 0 {
		return ""
	}
	list := append(ast.ArgumentDefinitionList(nil), args...)
	if sorted {
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	}
	described := false
	for _, arg := range list {
		if arg.Description != "" {
			described = true
		}
	}
	printOne := func(arg *ast.ArgumentDefinition) string {
		out := arg.Name + ": " + arg.Type.String()
		if arg.DefaultValue != nil {
			out += " = " + printValue(arg.DefaultValue)
		}
		return out + printDeprecated(arg.Directives)
	}
	if !described {
		parts := make([]string, len(list))
		for i, arg := range list {
			parts[i] = printOne(arg)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	var b strings.Builder
	b.WriteString("(\n")
	for i, arg := range list {
		b.WriteString(printDescription(arg.Description, indent+"  ", i == 0))
		b.WriteString(indent + "  " + printOne(arg) + "\n")
	}
	b.WriteString(indent + ")")
	return b.String()
}
