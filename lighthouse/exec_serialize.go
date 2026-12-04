package lighthouse

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/vektah/gqlparser/v2/ast"
)

// serialize writes a leaf value for its scalar or enum type.
func (s *Server) serialize(def *ast.Definition, value any) (any, error) {
	if def.Kind == ast.Enum {
		return s.serializeEnum(def, value)
	}
	switch def.Name {
	case "String":
		if str, ok := toString(value); ok {
			return str, nil
		}
		return nil, gqlErrorf("String cannot represent value: %s", show(value))
	case "ID":
		if str, ok := toString(value); ok {
			return str, nil
		}
		return nil, gqlErrorf("ID cannot represent value: %s", show(value))
	case "Int":
		if _, isBool := value.(bool); !isBool {
			if i, ok := toInt64(value); ok {
				if i > math.MaxInt32 || i < math.MinInt32 {
					return nil, gqlErrorf("Int cannot represent non 32-bit signed integer value: %d", i)
				}
				return i, nil
			}
		}
		return nil, gqlErrorf("Int cannot represent non-integer value: %s", show(value))
	case "Float":
		if _, isBool := value.(bool); !isBool {
			if f, ok := toFloat64(value); ok {
				return f, nil
			}
		}
		return nil, gqlErrorf("Float cannot represent non numeric value: %s", show(value))
	case "Boolean":
		if b, ok := toBool(value); ok {
			return b, nil
		}
		return nil, gqlErrorf("Boolean cannot represent a non boolean value: %s", show(value))
	}

	if scalar, ok := s.scalarFor(def); ok && scalar.Serialize != nil {
		return scalar.Serialize(value)
	}
	switch v := value.(type) {
	case time.Time:
		return v.Format(DateTimeFormat), nil
	case *time.Time:
		return v.Format(DateTimeFormat), nil
	case []byte:
		return string(v), nil
	}
	return value, nil
}

func (s *Server) serializeEnum(def *ast.Definition, value any) (any, error) {
	if values := s.info.enums[def.Name]; values != nil {
		if key, ok := keyOf(value); ok {
			if name, found := values.names[key]; found {
				return name, nil
			}
		}
	}
	if str, ok := value.(string); ok && def.EnumValues.ForName(str) != nil {
		return str, nil
	}
	return nil, gqlErrorf("Enum \"%s\" cannot represent value: %s", def.Name, show(value))
}

func show(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(data)
}
