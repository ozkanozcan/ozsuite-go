package seedgen

import (
	"fmt"
	"strings"
)

// DefaultStub is the built-in seeder template. A custom stub may use the same
// placeholders; see [Placeholders].
const DefaultStub = `package {{package}}

{{imports}}

// {{function}} is an auto generated seeder for the ` + "`{{table}}`" + ` table.
func {{function}}(ctx context.Context) error {
{{prerun_event}}{{statements}}{{postrun_event}}	return nil
}
{{helpers}}`

// Placeholders are the names a custom stub may use in {{double braces}}. Each
// block carries its own indentation and line breaks:
//
//   - package: the package clause's name.
//   - imports: the import declaration.
//   - function (also class): the seeder's Go function name.
//   - table: the table name.
//   - connection: empty, or the statement that selects the connection.
//   - statements: delete and inserts, with the foreign key and sequence
//     options applied, and the connection statement first.
//   - insert_statements: the insert statements alone.
//   - prerun_event, postrun_event: the event dispatches, or empty.
//   - helpers: helper functions for binary columns, or empty.
var Placeholders = []string{
	"package", "imports", "function", "class", "table", "connection",
	"statements", "insert_statements", "prerun_event", "postrun_event", "helpers",
}

// fill replaces every {{placeholder}} of stub. Text between double braces
// that is not a lowercase identifier is Go code (an empty struct literal
// inside a composite, for instance) and stays. An unknown identifier is an
// error, so a typo in a custom stub is reported instead of written into the
// seeder.
func fill(stub string, values map[string]string) (string, error) {
	var out strings.Builder
	rest := stub
	for {
		start := strings.Index(rest, "{{")
		if start < 0 {
			out.WriteString(rest)
			return out.String(), nil
		}
		out.WriteString(rest[:start])
		after := rest[start+2:]
		end := strings.Index(after, "}}")
		if end < 0 {
			out.WriteString(rest[start:])
			return out.String(), nil
		}
		name := strings.TrimSpace(after[:end])
		if !isPlaceholderName(name) {
			out.WriteString("{{")
			rest = after
			continue
		}
		value, ok := values[name]
		if !ok {
			return "", fmt.Errorf("%w: {{%s}}", ErrUnknownPlaceholder, name)
		}
		out.WriteString(value)
		rest = after[end+2:]
	}
}

func isPlaceholderName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && r != '_' {
			return false
		}
	}
	return true
}
