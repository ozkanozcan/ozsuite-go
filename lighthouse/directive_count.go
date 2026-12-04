package lighthouse

import (
	"github.com/vektah/gqlparser/v2/ast"
)

// relationDirectives maps relation directive names to their kinds.
var relationDirectives = map[string]relationKind{
	"belongsTo": belongsTo, "hasOne": hasOne, "hasMany": hasMany, "belongsToMany": belongsToMany,
	"hasOneThrough": hasOneThrough, "hasManyThrough": hasManyThrough, "morphOne": morphOne,
	"morphMany": morphMany, "morphToMany": morphToMany, "morphedByMany": morphedByMany,
}

// @count counts the rows of a relation (batched with one grouped query per level) or of a model.
func init() {
	register(&directive{
		name: "count",
		sdl: `"Returns the count of a given relationship or model."
directive @count(relation: String, model: String, scopes: [String!], columns: [String!], distinct: Boolean = false) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			column := "*"
			if columns, ok := dirStrings(d, "columns"); ok && len(columns) > 0 {
				column = columns[0]
			}
			agg := Aggregate{Function: AggCount, Column: column}
			if dirBool(d, "distinct") {
				agg.Function = AggCountDistinct
			}

			if name, ok := dirString(d, "relation"); ok {
				r, err := siblingRelation(b, name)
				if err != nil {
					return err
				}
				b.plan.model = r.related
				if err := b.scopesFrom(d); err != nil {
					return err
				}
				return b.setResolver("count", relationCountResolver(r, agg))
			}
			if !dirHas(d, "model") {
				return b.errorf("@count needs a `relation` or a `model`")
			}
			if err := b.scopesFrom(d); err != nil {
				return err
			}
			return b.setResolver("count", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				q := c.modelQuery(c.plan.model)
				q.Orders, q.Limit = nil, 0
				result, err := ds.Aggregate(c.ctx, q, agg)
				if err != nil {
					return c.fail(err)
				}
				var count int64
				if len(result) > 0 {
					count, _ = toInt64(result[0].Value)
				}
				return c.same(count, nil)
			})
		},
	})
}

// siblingRelation finds the relation of another field of the same type, for @count(relation:).
func siblingRelation(b *fieldBuilder, name string) (*relation, error) {
	if r := b.s.findRelation(b.site.typ.Name, name); r != nil {
		return r, nil
	}
	return nil, b.errorf("@%s needs a relation field [%s] with a relation directive on the same type", "count", name)
}

// findRelation finds the relation named name of a type: a field with that name, or with
// relation: name, that carries a relation directive. It returns nil when there is none.
func (s *Server) findRelation(typeName, name string) *relation {
	def := s.schema.Types[typeName]
	if def == nil {
		return nil
	}
	find := func(match func(field *ast.FieldDefinition, d *ast.Directive) bool) *relation {
		for _, field := range def.Fields {
			for _, d := range field.Directives {
				kind, ok := relationDirectives[d.Name]
				if !ok || !match(field, d) {
					continue
				}
				relatedType := field.Type.Name()
				if p := s.info.paginated[typeName+"."+field.Name]; p != nil {
					relatedType = p.node
				}
				return s.relationOf(kind, typeName, field, d, relatedType)
			}
		}
		return nil
	}
	if r := find(func(field *ast.FieldDefinition, d *ast.Directive) bool { return field.Name == name }); r != nil {
		return r
	}
	return find(func(field *ast.FieldDefinition, d *ast.Directive) bool { return dirStringOr(d, "relation", "") == name })
}

// relationNamed finds a relation of a type by name like findRelation and otherwise guesses it
// from Eloquent's conventions: a plural name is a hasMany of the singular model ("posts" ->
// Post), a singular name a belongsTo ("user" -> User through user_id).
func (s *Server) relationNamed(typeName, name string) *relation {
	if r := s.findRelation(typeName, name); r != nil {
		return r
	}
	kind := belongsTo
	if Plural(Singular(name)) == name && Singular(name) != name {
		kind = hasMany
	}
	relatedType := Studly(Singular(Snake(name)))
	field := &ast.FieldDefinition{Name: name}
	return s.relationOf(kind, typeName, field, &ast.Directive{Name: "relation"}, relatedType)
}

// relationCountResolver counts the related rows of every parent with one grouped query, or by
// loading the rows through a pivot table.
func relationCountResolver(r *relation, agg Aggregate) resolveFunc {
	return func(c *fieldCall) ([]any, []error) {
		ds, err := c.source()
		if err != nil {
			return c.fail(err)
		}
		values, err := aggregateRelated(c, ds, r, c.modelQuery(r.related), agg)
		if err != nil {
			return c.fail(err)
		}
		return values, nil
	}
}

// aggregateRelated computes an aggregate over the related rows of every parent that the query q
// (on the related table) matches: one grouped query, or in memory through a pivot table. Counts of
// parents without rows are 0, other aggregates nil.
func aggregateRelated(c *fieldCall, ds DataSource, r *relation, q Query, agg Aggregate) ([]any, error) {
	q.Orders, q.Limit = nil, 0
	values, keys := r.parentValues(c.parents)
	results := map[string]any{}
	if len(values) > 0 {
		if r.pivot != nil {
			grouped, err := loadRelated(c.ctx, ds, r, q, values)
			if err != nil {
				return nil, err
			}
			for key, rows := range grouped {
				results[key] = aggregateRows(rows, agg)
			}
		} else {
			q.Conditions = append(q.Conditions, In{Column: r.foreign, Values: values})
			q.Conditions = append(q.Conditions, r.relatedConditions()...)
			agg.GroupBy = r.foreign
			result, err := ds.Aggregate(c.ctx, q, agg)
			if err != nil {
				return nil, err
			}
			for _, row := range result {
				if key, ok := keyOf(row.Group); ok {
					results[key] = normalizeAggregate(row.Value, agg)
				}
			}
		}
	}
	out := make([]any, len(c.parents))
	for i := range c.parents {
		value, ok := results[keys[i]]
		switch {
		case ok:
			out[i] = value
		case agg.Function == AggCount || agg.Function == AggCountDistinct:
			out[i] = int64(0)
		}
	}
	return out, nil
}

// normalizeAggregate turns counts into int64.
func normalizeAggregate(value any, agg Aggregate) any {
	if agg.Function == AggCount || agg.Function == AggCountDistinct {
		n, _ := toInt64(value)
		return n
	}
	return value
}

// aggregateRows computes an aggregate over loaded rows.
func aggregateRows(rows []Row, agg Aggregate) any {
	switch agg.Function {
	case AggCount, AggCountDistinct:
		return countRows(rows, agg)
	}
	var numbers []float64
	allInts := true
	for _, row := range rows {
		value := row[agg.Column]
		f, ok := toFloat64(value)
		if !ok || value == nil {
			continue
		}
		if _, isInt := value.(int64); !isInt {
			allInts = false
		}
		numbers = append(numbers, f)
	}
	if len(numbers) == 0 {
		return nil
	}
	result := numbers[0]
	switch agg.Function {
	case AggSum, AggAvg:
		result = 0
		for _, n := range numbers {
			result += n
		}
		if agg.Function == AggAvg {
			return result / float64(len(numbers))
		}
	case AggMin:
		for _, n := range numbers {
			if n < result {
				result = n
			}
		}
	case AggMax:
		for _, n := range numbers {
			if n > result {
				result = n
			}
		}
	}
	if allInts {
		return int64(result)
	}
	return result
}

func countRows(rows []Row, agg Aggregate) int64 {
	if agg.Column == "*" {
		return int64(len(rows))
	}
	seen := map[string]bool{}
	var n int64
	for _, row := range rows {
		key, ok := keyOf(row[agg.Column])
		if !ok {
			continue
		}
		if agg.Function == AggCountDistinct {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		n++
	}
	return n
}
