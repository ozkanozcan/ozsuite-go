package lighthouse

import (
	"errors"

	"github.com/vektah/gqlparser/v2/ast"
)

// @hash replaces a string value with its hash from Config.Hasher, after validation.
func init() {
	register(&directive{
		name: "hash",
		sdl: `"Use Laravel hashing to transform an argument value."
directive @hash on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		validated: func(c *fieldCall, value any, d *ast.Directive) (any, error) {
			hasher := c.e.s.cfg.Hasher
			if hasher == nil {
				return nil, errors.New("lighthouse: @hash needs Config.Hasher")
			}
			return hashAll(c, hasher, value)
		},
	})
}

func hashAll(c *fieldCall, hasher Hasher, value any) (any, error) {
	switch v := value.(type) {
	case string:
		return hasher.Hash(c.ctx, v)
	case []any:
		for i, item := range v {
			hashed, err := hashAll(c, hasher, item)
			if err != nil {
				return nil, err
			}
			v[i] = hashed
		}
	}
	return value, nil
}
