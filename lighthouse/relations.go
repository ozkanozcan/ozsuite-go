package lighthouse

import (
	"context"
	"sort"

	"github.com/vektah/gqlparser/v2/ast"
)

// relationKind is the kind of a relation directive.
type relationKind int

const (
	belongsTo relationKind = iota
	hasOne
	hasMany
	belongsToMany
	hasOneThrough
	hasManyThrough
	morphOne
	morphMany
	morphToMany
	morphedByMany
)

func (k relationKind) many() bool {
	switch k {
	case hasMany, belongsToMany, hasManyThrough, morphMany, morphToMany, morphedByMany:
		return true
	}
	return false
}

// pivot is the intermediate table of a many-to-many relation.
type pivot struct {
	table string
	// foreignPivotKey is the pivot column that holds the parent's key.
	foreignPivotKey string
	// relatedPivotKey is the pivot column that holds the related row's key.
	relatedPivotKey string
	// morphType and morphValue restrict the pivot rows of polymorphic many-to-many relations.
	morphType, morphValue string
	// through marks the intermediate model of a has-one/many-through relation: its rows do not
	// become a pivot attribute.
	through bool
}

// relation describes how a relation field finds its rows, following Eloquent's conventions.
type relation struct {
	kind    relationKind
	related modelRef
	// parentKey is the parent column whose value identifies the related rows.
	parentKey string
	// foreign is the related column matched against the parent value (or the pivot's related key).
	foreign string
	pivot   *pivot
	// morphType and morphValue restrict the related rows of morphOne and morphMany.
	morphType, morphValue string
}

// relatedConditions are the conditions a relation puts on the related rows besides the key.
func (r *relation) relatedConditions() []Condition {
	if r.morphType == "" {
		return nil
	}
	return []Condition{Eq(r.morphType, r.morphValue)}
}

// pivotConditions are the conditions on the pivot rows besides the parent key.
func (r *relation) pivotConditions() []Condition {
	if r.pivot == nil || r.pivot.morphType == "" {
		return nil
	}
	return []Condition{Eq(r.pivot.morphType, r.pivot.morphValue)}
}

// relationOf builds the relation of a relation directive on a field of parentType that returns
// rows of relatedType.
func (s *Server) relationOf(kind relationKind, parentType string, field *ast.FieldDefinition, d *ast.Directive, relatedType string) *relation {
	parent := s.modelForType(parentType)
	related := s.modelForType(relatedType)
	name := dirStringOr(d, "relation", field.Name)
	parentSnake := Snake(parent.name)
	relatedSnake := Snake(related.name)

	r := &relation{kind: kind, related: related, parentKey: parent.key, foreign: related.key}
	switch kind {
	case belongsTo:
		r.parentKey = dirStringOr(d, "foreignKey", Snake(name)+"_id")
		r.foreign = dirStringOr(d, "ownerKey", related.key)
	case hasOne, hasMany:
		r.parentKey = dirStringOr(d, "localKey", parent.key)
		r.foreign = dirStringOr(d, "foreignKey", parentSnake+"_id")
	case belongsToMany:
		names := []string{Singular(parentSnake), Singular(relatedSnake)}
		sort.Strings(names)
		r.parentKey = dirStringOr(d, "parentKey", parent.key)
		r.foreign = dirStringOr(d, "relatedKey", related.key)
		r.pivot = &pivot{
			table:           dirStringOr(d, "table", names[0]+"_"+names[1]),
			foreignPivotKey: dirStringOr(d, "foreignPivotKey", parentSnake+"_id"),
			relatedPivotKey: dirStringOr(d, "relatedPivotKey", relatedSnake+"_id"),
		}
	case hasOneThrough, hasManyThrough:
		// Country.posts through User: users.country_id = countries.id, posts.user_id = users.id.
		through := s.modelByClass(dirStringOr(d, "through", ""))
		r.parentKey = dirStringOr(d, "localKey", parent.key)
		r.foreign = dirStringOr(d, "secondKey", Snake(through.name)+"_id")
		r.pivot = &pivot{
			table:           through.table,
			foreignPivotKey: dirStringOr(d, "firstKey", parentSnake+"_id"),
			relatedPivotKey: dirStringOr(d, "secondLocalKey", through.key),
			through:         true,
		}
	case morphOne, morphMany:
		// Post.images: images.imageable_id = posts.id and images.imageable_type = "Post".
		morph := dirStringOr(d, "morphName", Singular(Snake(name))+"able")
		r.parentKey = dirStringOr(d, "localKey", parent.key)
		r.foreign = dirStringOr(d, "foreignKey", morph+"_id")
		r.morphType = dirStringOr(d, "morphType", morph+"_type")
		r.morphValue = s.morphValue(parentType)
	case morphToMany:
		// Post.tags: taggables.taggable_id = posts.id, taggable_type = "Post", tag_id = tags.id.
		morph := dirStringOr(d, "morphName", Singular(Snake(name))+"able")
		r.parentKey = dirStringOr(d, "parentKey", parent.key)
		r.foreign = dirStringOr(d, "relatedKey", related.key)
		r.pivot = &pivot{
			table:           dirStringOr(d, "table", Plural(morph)),
			foreignPivotKey: dirStringOr(d, "foreignPivotKey", morph+"_id"),
			relatedPivotKey: dirStringOr(d, "relatedPivotKey", Singular(relatedSnake)+"_id"),
			morphType:       morph + "_type",
			morphValue:      s.morphValue(parentType),
		}
	case morphedByMany:
		// Tag.posts: taggables.tag_id = tags.id, taggable_type = "Post", taggable_id = posts.id.
		morph := dirStringOr(d, "morphName", Singular(parentSnake)+"able")
		r.parentKey = dirStringOr(d, "parentKey", parent.key)
		r.foreign = dirStringOr(d, "relatedKey", related.key)
		r.pivot = &pivot{
			table:           dirStringOr(d, "table", Plural(morph)),
			foreignPivotKey: dirStringOr(d, "foreignPivotKey", Singular(parentSnake)+"_id"),
			relatedPivotKey: dirStringOr(d, "relatedPivotKey", morph+"_id"),
			morphType:       morph + "_type",
			morphValue:      s.morphValue(relatedType),
		}
	}
	return r
}

// morphValue is the value polymorphic type columns hold for a type: its MorphMap alias, the class
// of its @model or the model name.
func (s *Server) morphValue(typeName string) string {
	model := s.modelForType(typeName)
	aliases := make([]string, 0, len(s.morphMap))
	for alias := range s.morphMap {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	for _, alias := range aliases {
		if target := s.morphMap[alias]; target == typeName || target == model.name || classBasename(target) == model.name {
			return alias
		}
	}
	// Like Eloquent without a morph map: the model class, when @model names one.
	if def := s.schema.Types[typeName]; def != nil {
		if class, ok := dirString(def.Directives.ForName("model"), "class"); ok && class != "" {
			return class
		}
	}
	return model.name
}

// morphType maps a stored polymorphic type value to a type name of the schema.
func (s *Server) morphType(value string) string {
	if target, ok := s.morphMap[value]; ok {
		value = target
	}
	if def := s.schema.Types[value]; def != nil {
		return value
	}
	base := classBasename(value)
	if def := s.schema.Types[base]; def != nil {
		return base
	}
	for name, def := range s.schema.Types {
		if d := def.Directives.ForName("model"); d != nil {
			if class, ok := dirString(d, "class"); ok && (class == value || classBasename(class) == base) {
				return name
			}
		}
	}
	return base
}

// parentValues returns the distinct parent key values and each parent's key (empty when it has
// none).
func (r *relation) parentValues(parents []any) ([]any, []string) {
	var values []any
	keys := make([]string, len(parents))
	seen := map[string]bool{}
	for i, parent := range parents {
		value, _ := attribute(parent, r.parentKey)
		key, ok := keyOf(value)
		if !ok {
			continue
		}
		keys[i] = key
		if !seen[key] {
			seen[key] = true
			values = append(values, value)
		}
	}
	return values, keys
}

// loadRelated loads the related rows of every parent value: one query, or two through a pivot
// table. Rows are grouped by the parent key; pivot relations add a "pivot" attribute.
func loadRelated(ctx context.Context, ds DataSource, r *relation, q Query, values []any) (map[string][]Row, error) {
	out := map[string][]Row{}
	if len(values) == 0 {
		return out, nil
	}
	if r.pivot == nil {
		q = q.Clone()
		q.Conditions = append(q.Conditions, In{Column: r.foreign, Values: values})
		q.Conditions = append(q.Conditions, r.relatedConditions()...)
		rows, err := ds.Select(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if key, ok := keyOf(row[r.foreign]); ok {
				out[key] = append(out[key], row)
			}
		}
		return out, nil
	}

	pivotRows, err := ds.Select(ctx, Query{
		Table:      r.pivot.table,
		Conditions: append([]Condition{In{Column: r.pivot.foreignPivotKey, Values: values}}, r.pivotConditions()...),
	})
	if err != nil {
		return nil, err
	}
	var relatedValues []any
	seen := map[string]bool{}
	byRelated := map[string][]Row{}
	for _, pivotRow := range pivotRows {
		key, ok := keyOf(pivotRow[r.pivot.relatedPivotKey])
		if !ok {
			continue
		}
		byRelated[key] = append(byRelated[key], pivotRow)
		if !seen[key] {
			seen[key] = true
			relatedValues = append(relatedValues, pivotRow[r.pivot.relatedPivotKey])
		}
	}
	if len(relatedValues) == 0 {
		return out, nil
	}
	q = q.Clone()
	q.Conditions = append(q.Conditions, In{Column: r.foreign, Values: relatedValues})
	related, err := ds.Select(ctx, q)
	if err != nil {
		return nil, err
	}
	// Keep the related query's order for every parent.
	for _, row := range related {
		key, ok := keyOf(row[r.foreign])
		if !ok {
			continue
		}
		for _, pivotRow := range byRelated[key] {
			parentKey, ok := keyOf(pivotRow[r.pivot.foreignPivotKey])
			if !ok {
				continue
			}
			if r.pivot.through {
				out[parentKey] = append(out[parentKey], row)
				continue
			}
			withPivot := copyRow(row)
			withPivot["pivot"] = pivotRow
			out[parentKey] = append(out[parentKey], withPivot)
		}
	}
	return out, nil
}

// singleParentQuery narrows a related query to the rows of one parent value, for paginated
// relations.
func singleParentQuery(ctx context.Context, ds DataSource, r *relation, q Query, value any) (Query, error) {
	q = q.Clone()
	if r.pivot == nil {
		q.Conditions = append(q.Conditions, Eq(r.foreign, value))
		q.Conditions = append(q.Conditions, r.relatedConditions()...)
		return q, nil
	}
	pivotRows, err := ds.Select(ctx, Query{
		Table:      r.pivot.table,
		Conditions: append([]Condition{Eq(r.pivot.foreignPivotKey, value)}, r.pivotConditions()...),
	})
	if err != nil {
		return q, err
	}
	related := make([]any, 0, len(pivotRows))
	for _, row := range pivotRows {
		related = append(related, row[r.pivot.relatedPivotKey])
	}
	q.Conditions = append(q.Conditions, In{Column: r.foreign, Values: related})
	return q, nil
}

// exists returns the condition that the parent rows have related rows matching inner (Eloquent's
// whereHas). With count set, the number of related rows must compare with it instead; parents
// without related rows count as zero.
func (r *relation) exists(inner []Condition, count *CountCompare) Condition {
	related := Query{Table: r.related.table, Conditions: append(append([]Condition(nil), inner...), r.relatedConditions()...)}
	var sub InQuery
	if r.pivot == nil {
		sub = InQuery{Column: r.parentKey, Select: r.foreign, Query: related}
	} else {
		pivotConditions := append([]Condition{InQuery{Column: r.pivot.relatedPivotKey, Select: r.foreign, Query: related}}, r.pivotConditions()...)
		sub = InQuery{Column: r.parentKey, Select: r.pivot.foreignPivotKey, Query: Query{Table: r.pivot.table, Conditions: pivotConditions}}
	}
	if count == nil || (count.Operator == OpGe && count.Value == 1) || (count.Operator == OpGt && count.Value == 0) {
		return sub
	}
	if compareCount(0, *count) {
		// Parents without related rows match: exclude the parents whose count does not match.
		sub.Count = &CountCompare{Operator: negateOperator(count.Operator), Value: count.Value}
		sub.Negate = true
		return sub
	}
	sub.Count = count
	return sub
}

func compareCount(n int, c CountCompare) bool {
	switch c.Operator {
	case OpEq:
		return n == c.Value
	case OpNe:
		return n != c.Value
	case OpLt:
		return n < c.Value
	case OpLe:
		return n <= c.Value
	case OpGt:
		return n > c.Value
	case OpGe:
		return n >= c.Value
	}
	return false
}

func negateOperator(op Operator) Operator {
	switch op {
	case OpEq:
		return OpNe
	case OpNe:
		return OpEq
	case OpLt:
		return OpGe
	case OpLe:
		return OpGt
	case OpGt:
		return OpLe
	case OpGe:
		return OpLt
	}
	return op
}
