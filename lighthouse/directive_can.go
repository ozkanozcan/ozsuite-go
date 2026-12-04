package lighthouse

import (
	"errors"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// The @can family checks abilities through Config.Gate:
//
//   - @canModel checks the ability on the model type (GateCheck.Model, no Subject);
//   - @canFind finds the models whose keys are in the argument named by find and checks each;
//   - @canQuery runs the field's query (with its argument constraints) and checks each result;
//   - @canResolved checks each value the resolver returned;
//   - @canRoot checks each parent object;
//   - @can is the older combined form (resolved, find, query, root, otherwise the model).
//
// injectArgs passes the processed arguments as the first GateCheck.Args entry, args adds static
// values. action decides what a denied user gets: the Gate's AuthorizationError (EXCEPTION_PASS,
// the default), always "This action is unauthorized." (EXCEPTION_NOT_AUTHORIZED) or returnValue as
// the field value (RETURN_VALUE).
func init() {
	common := `ability: String!, injectArgs: Boolean! = false, args: _LighthouseAny, action: CanAction! = EXCEPTION_PASS, returnValue: _LighthouseAny`
	register(&directive{
		name: "can",
		sdl: `"Check a policy to ensure the current user is authorized to access a field. Deprecated: use the @can* family."
directive @can(ability: [String!]!, resolved: Boolean! = false, model: String, args: _LighthouseAny, injectArgs: Boolean! = false, query: Boolean! = false, scopes: [String!], find: String, findOrFail: Boolean! = true, root: Boolean! = false, action: CanAction! = EXCEPTION_PASS, returnValue: _LighthouseAny) repeatable on FIELD_DEFINITION

"What to do when the user is not authorized by an @can* directive."
enum CanAction {
  "Pass the exception to the client."
  EXCEPTION_PASS
  "Throw a generic not authorized exception to conceal the real error."
  EXCEPTION_NOT_AUTHORIZED
  "Return the value given in returnValue to conceal the real error."
  RETURN_VALUE
}`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			switch {
			case dirBool(d, "resolved"):
				return canField(b, d, canResolved)
			case dirHas(d, "find"):
				return canField(b, d, canFind)
			case dirBool(d, "query"):
				return canField(b, d, canQuery)
			case dirBool(d, "root"):
				return canField(b, d, canRoot)
			}
			return canField(b, d, canModel)
		},
	})
	register(&directive{
		name: "canModel",
		sdl: `"Check a policy against the model type to ensure the current user is authorized to access a field."
directive @canModel(` + common + `, model: String) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return canField(b, d, canModel) },
	})
	register(&directive{
		name: "canFind",
		sdl: `"Check a policy against the models whose primary keys are in the find argument."
directive @canFind(` + common + `, find: String!, model: String, findOrFail: Boolean! = true, scopes: [String!]) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return canField(b, d, canFind) },
	})
	register(&directive{
		name: "canQuery",
		sdl: `"Check a policy against the models that the field's query returns."
directive @canQuery(` + common + `, scopes: [String!]) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return canField(b, d, canQuery) },
	})
	register(&directive{
		name: "canResolved",
		sdl: `"Check a policy against the values the field resolver returns. Only use it on fields that do not mutate data."
directive @canResolved(` + common + `) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return canField(b, d, canResolved) },
	})
	register(&directive{
		name: "canRoot",
		sdl: `"Check a policy against the root object of the field."
directive @canRoot(` + common + `) repeatable on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return canField(b, d, canRoot) },
	})
}

type canKind int

const (
	canModel canKind = iota
	canFind
	canQuery
	canResolved
	canRoot
)

// canSpec is a configured @can* directive.
type canSpec struct {
	abilities   []string
	model       modelRef
	injectArgs  bool
	static      []any
	action      string
	returnValue any
	find        string
	findOrFail  bool
	scopes      []string
}

func canField(b *fieldBuilder, d *ast.Directive, kind canKind) error {
	spec := &canSpec{
		model:       b.plan.model,
		injectArgs:  dirBool(d, "injectArgs"),
		action:      dirStringOr(d, "action", "EXCEPTION_PASS"),
		returnValue: dirArg(d, "returnValue"),
		find:        dirStringOr(d, "find", ""),
		findOrFail:  dirArg(d, "findOrFail") != false,
	}
	spec.abilities, _ = dirStrings(d, "ability")
	if len(spec.abilities) == 0 {
		return b.errorf("@%s needs an ability", d.Name)
	}
	if kind == canRoot {
		spec.model = b.s.modelForType(b.site.typ.Name)
	}
	if class, ok := dirString(d, "model"); ok {
		spec.model = b.s.modelByClass(class)
	}
	switch static := dirArg(d, "args").(type) {
	case nil:
	case []any:
		spec.static = static
	default:
		spec.static = []any{static}
	}
	spec.scopes, _ = dirStrings(d, "scopes")
	for _, scope := range spec.scopes {
		if _, ok := b.s.scopes[spec.model.name+"."+scope]; !ok {
			return b.errorf("no scope [%s] is registered for the model [%s]", scope, spec.model.name)
		}
	}

	switch kind {
	case canModel, canFind, canRoot:
		check := func(c *fieldCall, next resolveFunc) ([]any, []error) {
			if kind == canRoot {
				return spec.perParent(c, c.parents, next)
			}
			subjects := []any{nil}
			if kind == canFind {
				found, err := spec.findModels(c)
				if err != nil {
					return c.fail(err)
				}
				subjects = found
			}
			for _, subject := range subjects {
				if denied, err := spec.check(c, subject); err != nil || denied != nil {
					return spec.deny(c, denied, err)
				}
			}
			return next(c)
		}
		if spec.injectArgs {
			b.use(check)
		} else {
			b.guard(check)
		}
	case canQuery:
		b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
			ds, err := c.source()
			if err != nil {
				return c.fail(err)
			}
			q := c.modelQuery(spec.model)
			for _, scope := range spec.scopes {
				c.e.s.scopes[spec.model.name+"."+scope](&q, nil)
			}
			rows, err := ds.Select(c.ctx, q)
			if err != nil {
				return c.fail(err)
			}
			for _, row := range rows {
				if denied, err := spec.check(c, row); err != nil || denied != nil {
					return spec.deny(c, denied, err)
				}
			}
			return next(c)
		})
	case canResolved:
		b.use(func(c *fieldCall, next resolveFunc) ([]any, []error) {
			values, errs := next(c)
			for i, value := range values {
				if errs != nil && errs[i] != nil {
					continue
				}
				subjects := []any{value}
				if items, ok := listItems(value); ok {
					subjects = items
				}
				for _, subject := range subjects {
					denied, err := spec.check(c, subject)
					if err == nil && denied == nil {
						continue
					}
					replacement, failure := spec.denial(denied, err)
					if failure != nil {
						if errs == nil {
							errs = make([]error, len(values))
						}
						errs[i] = failure
					}
					values[i] = replacement
					break
				}
			}
			return values, errs
		})
	}
	return nil
}

// perParent checks each parent and resolves the allowed ones.
func (spec *canSpec) perParent(c *fieldCall, parents []any, next resolveFunc) ([]any, []error) {
	values := make([]any, len(parents))
	var errs []error
	var allowed []int
	for i, parent := range parents {
		denied, err := spec.check(c, parent)
		if err == nil && denied == nil {
			allowed = append(allowed, i)
			continue
		}
		replacement, failure := spec.denial(denied, err)
		values[i] = replacement
		if failure != nil {
			if errs == nil {
				errs = make([]error, len(parents))
			}
			errs[i] = failure
		}
	}
	if len(allowed) == 0 {
		return values, errs
	}
	sub := *c
	sub.parents = make([]any, len(allowed))
	for j, i := range allowed {
		sub.parents[j] = parents[i]
	}
	subValues, subErrs := next(&sub)
	for j, i := range allowed {
		if j < len(subValues) {
			values[i] = subValues[j]
		}
		if subErrs != nil && subErrs[j] != nil {
			if errs == nil {
				errs = make([]error, len(parents))
			}
			errs[i] = subErrs[j]
		}
	}
	return values, errs
}

// check asks the Gate for every ability. It returns the denial (an AuthorizationError) or an
// unexpected error; both nil means allowed.
func (spec *canSpec) check(c *fieldCall, subject any) (*AuthorizationError, error) {
	gate := c.e.s.cfg.Gate
	if gate == nil {
		return nil, errors.New("lighthouse: the @can directives need Config.Gate")
	}
	user, err := CurrentUser(c.ctx)
	if err != nil {
		return nil, err
	}
	var args []any
	if spec.injectArgs {
		args = append(args, c.args)
	}
	args = append(args, spec.static...)
	for _, ability := range spec.abilities {
		ok, err := gate.Check(c.ctx, GateCheck{Ability: ability, Model: spec.model.name, Subject: subject, Args: args, User: user})
		var authz *AuthorizationError
		if errors.As(err, &authz) {
			return authz, nil
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			return &AuthorizationError{}, nil
		}
	}
	return nil, nil
}

// denial returns the field value and error for a denied check, by the action.
func (spec *canSpec) denial(denied *AuthorizationError, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	switch spec.action {
	case "RETURN_VALUE":
		return spec.returnValue, nil
	case "EXCEPTION_NOT_AUTHORIZED":
		return nil, &AuthorizationError{}
	}
	return nil, denied
}

func (spec *canSpec) deny(c *fieldCall, denied *AuthorizationError, err error) ([]any, []error) {
	value, failure := spec.denial(denied, err)
	return c.same(value, failure)
}

// findModels loads the models whose keys are in the find argument (a dotted path).
func (spec *canSpec) findModels(c *fieldCall) ([]any, error) {
	args := c.args
	if args == nil {
		args = c.raw
	}
	value, _ := lookupPath(args, spec.find)
	var ids []any
	switch v := value.(type) {
	case nil:
	case []any:
		ids = v
	default:
		ids = []any{v}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ds, err := c.source()
	if err != nil {
		return nil, err
	}
	model := spec.model
	q := Query{Table: model.table, Conditions: []Condition{In{Column: model.key, Values: ids}}}
	q.Conditions = append(q.Conditions, c.e.s.baseConditions(model, c.parts.trashed, c.parts.withoutScopes)...)
	for _, scope := range spec.scopes {
		c.e.s.scopes[model.name+"."+scope](&q, nil)
	}
	rows, err := ds.Select(c.ctx, q)
	if err != nil {
		return nil, err
	}
	if spec.findOrFail && len(rows) < len(ids) {
		seen := map[string]bool{}
		for _, row := range rows {
			if key, ok := keyOf(row[model.key]); ok {
				seen[key] = true
			}
		}
		var missing []string
		for _, id := range ids {
			if key, ok := keyOf(id); ok && !seen[key] {
				text, _ := toString(id)
				missing = append(missing, text)
			}
		}
		if len(missing) > 0 {
			return nil, NewClientError("No query results for model [%s] %s", model.name, strings.Join(missing, ", "))
		}
	}
	return rowsToAny(rows), nil
}
