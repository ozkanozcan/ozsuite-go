package lighthouse

import (
	"context"
	"errors"

	"github.com/vektah/gqlparser/v2/ast"
)

// errNoDataSource is returned when a directive needs a DataSource and the request has none.
var errNoDataSource = errors.New("lighthouse: the request has no DataSource; set Config.DataSource or use WithDataSource")

// fieldCall is one batched resolution of a field: the parents of a level and their (shared)
// arguments.
type fieldCall struct {
	ctx     context.Context
	e       *execution
	plan    *fieldPlan
	fields  []*ast.Field
	parents []any
	// raw are the coerced arguments; after processing they hold the prepared values.
	raw Row
	// args are the arguments resolvers receive.
	args Row
	// parts are the query constraints of the arguments.
	parts queryParts
	// path is the response path of the field on the first parent.
	path []any
}

// execute runs the guards, processes the arguments and runs the middleware and the resolver.
func (p *fieldPlan) execute(c *fieldCall) ([]any, []error) {
	core := func(c *fieldCall) ([]any, []error) {
		if err := c.processArgs(); err != nil {
			return nil, failAll(len(c.parents), err)
		}
		resolve := p.resolver
		if resolve == nil {
			resolve = attributeResolver
		}
		for i := len(p.middleware) - 1; i >= 0; i-- {
			resolve = wrap(p.middleware[i], resolve)
		}
		return resolve(c)
	}
	run := resolveFunc(core)
	for i := len(p.guards) - 1; i >= 0; i-- {
		run = wrap(p.guards[i], run)
	}
	return run(c)
}

func wrap(m middleware, next resolveFunc) resolveFunc {
	return func(c *fieldCall) ([]any, []error) { return m(c, next) }
}

// attributeResolver reads the field's attribute from every parent.
func attributeResolver(c *fieldCall) ([]any, []error) {
	return defaultResolve(c.parents, c.plan.attribute, c.args)
}

// processArgs runs the argument pipeline.
func (c *fieldCall) processArgs() error {
	p := c.plan
	cfg := c.e.s.cfg
	values := c.raw
	if err := prepare(p.args, values, !cfg.DisableTrimStrings || p.trim, !cfg.DisableEmptyStringsToNull || p.emptyToNull); err != nil {
		return err
	}
	if p.hasRules {
		var rules []FieldRules
		if err := collectRules(p.args, values, "", &rules); err != nil {
			return err
		}
		if p.validator != nil {
			found, err := validatorRules(p.validator, values, "")
			if err != nil {
				return err
			}
			rules = append(rules, found...)
		}
		if len(rules) > 0 {
			messages, err := cfg.Validator.Validate(c.ctx, values, rules)
			if err != nil {
				return err
			}
			if len(messages) > 0 {
				return &ValidationError{Messages: messages}
			}
		}
	}
	if err := applyValidated(c, p.args, values); err != nil {
		return err
	}
	if err := inject(c, values); err != nil {
		return err
	}
	if err := collectConstraints(c, p.args, values, &c.parts); err != nil {
		return err
	}
	c.args = finalize(p.args, values)
	return nil
}

// source returns the request's DataSource.
func (c *fieldCall) source() (DataSource, error) {
	ds := DataSourceFrom(c.ctx)
	if ds == nil {
		return nil, errNoDataSource
	}
	return ds, nil
}

// params builds what a registered resolver receives for one parent.
func (c *fieldCall) params(root any) ResolveParams {
	return ResolveParams{
		Context:    c.ctx,
		Root:       root,
		Args:       c.args,
		ParentType: c.plan.typ.Name,
		FieldName:  c.plan.def.Name,
	}
}

// modelQuery builds the query of a model resolver: the field's own constraints, the argument
// constraints, scopes and the custom builder.
func (c *fieldCall) modelQuery(model modelRef) Query {
	p := c.plan
	q := Query{Table: model.table}
	q.Conditions = append(q.Conditions, p.fieldConditions...)
	q.Conditions = append(q.Conditions, c.parts.conditions...)
	if c.parts.hasKeys {
		q.Conditions = append(q.Conditions, In{Column: model.key, Values: c.parts.keys})
	}
	q.Orders = append(q.Orders, c.parts.orders...)
	q.Orders = append(q.Orders, p.fieldOrders...)
	q.Limit = c.parts.limit
	q.Conditions = append(q.Conditions, c.e.s.baseConditions(model, c.parts.trashed, c.parts.withoutScopes)...)
	for _, name := range p.scopes {
		if scope, ok := c.e.s.scopes[model.name+"."+name]; ok {
			scope(&q, nil)
		}
	}
	for _, fn := range p.fieldBuilders {
		fn(&q)
	}
	for _, fn := range c.parts.apply {
		fn(&q)
	}
	if p.builder != nil {
		p.builder(&q, c.args)
	}
	return q
}

// baseConditions are the conditions every query of a model gets: the soft delete filter (for
// trashed "with", "only" or "without") and the global scopes that are not removed.
func (s *Server) baseConditions(model modelRef, trashed string, without map[string]bool) []Condition {
	var out []Condition
	if model.deletedAt != "" {
		switch trashed {
		case "with":
		case "only":
			out = append(out, Null{Column: model.deletedAt, Negate: true})
		default:
			out = append(out, Null{Column: model.deletedAt})
		}
	}
	scopes := s.globalScopes[model.name]
	if len(scopes) == 0 && model.name != "" {
		for class, list := range s.globalScopes {
			if classBasename(class) == model.name {
				scopes = list
				break
			}
		}
	}
	if len(scopes) > 0 {
		q := Query{Table: model.table}
		for _, scope := range scopes {
			if !without[scope.name] {
				scope.fn(&q, nil)
			}
		}
		out = append(out, q.Conditions...)
	}
	return out
}

// each runs fn for every parent and collects the values and errors.
func (c *fieldCall) each(fn func(root any) (any, error)) ([]any, []error) {
	values := make([]any, len(c.parents))
	var errs []error
	for i, parent := range c.parents {
		value, err := fn(parent)
		if err != nil {
			if errs == nil {
				errs = make([]error, len(c.parents))
			}
			errs[i] = err
			continue
		}
		values[i] = value
	}
	return values, errs
}

// rowsToAny converts rows to the list values the executor completes.
func rowsToAny(rows []Row) []any {
	out := make([]any, len(rows))
	for i, row := range rows {
		out[i] = row
	}
	return out
}

// same returns value for every parent, or err for every parent.
func (c *fieldCall) same(value any, err error) ([]any, []error) {
	if err != nil {
		return nil, failAll(len(c.parents), err)
	}
	values := make([]any, len(c.parents))
	for i := range values {
		values[i] = value
	}
	return values, nil
}

// fail returns err for every parent.
func (c *fieldCall) fail(err error) ([]any, []error) {
	return nil, failAll(len(c.parents), err)
}
