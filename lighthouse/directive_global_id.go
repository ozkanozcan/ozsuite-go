package lighthouse

import (
	"encoding/base64"
	"errors"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// @globalId encodes a field value as a Relay global ID, base64("Type:id") with the parent type,
// and decodes an argument: to [type, id] (ARRAY, the default), only the type (TYPE) or only the id
// (ID).
func init() {
	register(&directive{
		name: "globalId",
		sdl: `"Converts between IDs/types and global IDs. On a field, it encodes the value. On an argument, it decodes the value."
directive @globalId(decode: GlobalIdDecode = ARRAY) on FIELD_DEFINITION | INPUT_FIELD_DEFINITION | ARGUMENT_DEFINITION

"Options for the decode argument of @globalId."
enum GlobalIdDecode {
  "Return an array of [type, id]."
  ARRAY
  "Return only the type."
  TYPE
  "Return only the id."
  ID
}`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			typeName := b.site.typ.Name
			b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				values, errs := next(c)
				for i, value := range values {
					if value == nil || (errs != nil && errs[i] != nil) {
						continue
					}
					values[i] = EncodeGlobalID(typeName, value)
				}
				return values, errs
			})
			return nil
		},
		transform: func(value any, d *ast.Directive) any {
			mode := dirStringOr(d, "decode", "ARRAY")
			decode := func(item any) any {
				text, ok := item.(string)
				if !ok {
					return item
				}
				typeName, id, err := DecodeGlobalID(text)
				if err != nil {
					return item
				}
				switch mode {
				case "TYPE":
					return typeName
				case "ID":
					return id
				}
				return []any{typeName, id}
			}
			if items, ok := value.([]any); ok {
				out := make([]any, len(items))
				for i, item := range items {
					out[i] = decode(item)
				}
				return out
			}
			return decode(value)
		},
	})
}

// EncodeGlobalID returns the Relay global ID of an object: base64 of "Type:id".
func EncodeGlobalID(typeName string, id any) string {
	text, ok := toString(id)
	if !ok {
		text = show(id)
	}
	return base64.StdEncoding.EncodeToString([]byte(typeName + ":" + text))
}

// DecodeGlobalID splits a Relay global ID into its type and id.
func DecodeGlobalID(globalID string) (typeName, id string, err error) {
	data, err := base64.StdEncoding.DecodeString(globalID)
	if err != nil {
		return "", "", err
	}
	typeName, id, ok := strings.Cut(string(data), ":")
	if !ok || typeName == "" {
		return "", "", errors.New("lighthouse: not a global ID")
	}
	return typeName, id, nil
}
