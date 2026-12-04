package columnsortable

import "strings"

type allowed struct {
	list    []string
	hasList bool
	check   func(string) bool
	aliases []string
}

func (a allowed) allows(column string) bool {
	if a.hasList {
		return contains(a.list, column)
	}
	if a.check != nil {
		return a.check(column)
	}

	return false
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}

	return false
}

// RelationKind is the kind of a relation.
type RelationKind string

// Relation kinds.
const (
	KindHasOne    RelationKind = "has_one"
	KindBelongsTo RelationKind = "belongs_to"
	KindMorphOne  RelationKind = "morph_one"
)

// Relation is a relation that ?sort=relation.column may sort by. It is the PHP
// $sortableRelations entry plus the keys the PHP package finds by reflection.
type Relation struct {
	name         string
	relatedTable string
	kind         RelationKind
	// unsupported is the label of a relation that cannot be joined.
	unsupported string
	// keys: HasOne foreign (related) and local (parent); BelongsTo foreign
	// (parent) and owner (related).
	foreignKey, otherKey  string
	morphType, morphClass string
	allowed               allowed
}

// HasOne declares a hasOne relation: relatedTable.foreignKey = parent.localKey.
func HasOne(name, relatedTable, foreignKey, localKey string) *Relation {
	return &Relation{name: name, relatedTable: relatedTable, kind: KindHasOne, foreignKey: foreignKey, otherKey: localKey}
}

// BelongsTo declares a belongsTo relation: parent.foreignKey = relatedTable.ownerKey.
func BelongsTo(name, relatedTable, foreignKey, ownerKey string) *Relation {
	return &Relation{name: name, relatedTable: relatedTable, kind: KindBelongsTo, foreignKey: foreignKey, otherKey: ownerKey}
}

// MorphOne declares a morphOne relation: like HasOne, and only rows whose
// morphType column equals morphClass join.
func MorphOne(name, relatedTable, foreignKey, localKey, morphType, morphClass string) *Relation {
	return &Relation{
		name: name, relatedTable: relatedTable, kind: KindMorphOne,
		foreignKey: foreignKey, otherKey: localKey, morphType: morphType, morphClass: morphClass,
	}
}

// Unsupported declares a relation that exists but cannot be sorted by (has_many,
// morph_many, morph_to...): the request gets [ErrNotJoinable] (code 2) instead
// of [ErrUnknownRelation] (code 1).
func Unsupported(name, kind string) *Relation {
	return &Relation{name: name, unsupported: kind}
}

// Sortable lists the columns of the related table that may be sorted by.
func (r *Relation) Sortable(columns ...string) *Relation {
	c := *r
	c.allowed.list, c.allowed.hasList = append([]string(nil), columns...), true

	return &c
}

// SortableWith decides per column with a function, used when no list is set.
func (r *Relation) SortableWith(check func(column string) bool) *Relation {
	c := *r
	c.allowed.check = check

	return &c
}

// SortableAs lists aliases of the related model, ordered as they are.
func (r *Relation) SortableAs(aliases ...string) *Relation {
	c := *r
	c.allowed.aliases = append([]string(nil), aliases...)

	return &c
}

// Name returns the relation name used in sort=name.column.
func (r *Relation) Name() string { return r.name }

// RelatedTable returns the related table.
func (r *Relation) RelatedTable() string { return r.relatedTable }

func (r *Relation) label() string {
	if r.unsupported != "" {
		return r.unsupported
	}

	return string(r.kind)
}

// Spec says what a model lets requests sort by: the PHP $sortable, $sortableAs,
// $sortableRelations and {column}Sortable hooks as data. Build it once and share
// it; it is not changed after construction.
type Spec struct {
	table     string
	allowed   allowed
	relations []*Relation
	hooks     []string
}

// NewSpec returns a spec for table that allows nothing yet. Add columns with
// [Spec.Sortable]: unlike the PHP package there is no schema look-up to fall
// back on.
func NewSpec(table string) *Spec { return &Spec{table: table} }

func (s *Spec) clone() *Spec {
	c := *s

	return &c
}

// Sortable lists the columns that may be sorted by ($sortable).
func (s *Spec) Sortable(columns ...string) *Spec {
	c := s.clone()
	c.allowed.list, c.allowed.hasList = append([]string(nil), columns...), true

	return c
}

// SortableWith decides per column with a function, used when no list is set.
func (s *Spec) SortableWith(check func(column string) bool) *Spec {
	c := s.clone()
	c.allowed.check = check

	return c
}

// SortableAs lists aliases ($sortableAs): sorted by as they are, without a
// table prefix and without a column check. Use them for "select name as
// nick_name" and for counts.
func (s *Spec) SortableAs(aliases ...string) *Spec {
	c := s.clone()
	c.allowed.aliases = append([]string(nil), aliases...)

	return c
}

// Relation declares a relation that may be sorted by.
func (s *Spec) Relation(r *Relation) *Spec {
	c := s.clone()
	c.relations = append(append([]*Relation(nil), s.relations...), r)

	return c
}

// Hook marks a sort parameter as handled by a hook (the PHP {column}Sortable
// method): column for a column of this model, relation.column for a relation
// column. [Plan.Hook] then names it and no ORDER BY is planned.
func (s *Spec) Hook(parameter string) *Spec {
	c := s.clone()
	c.hooks = append(append([]string(nil), s.hooks...), parameter)

	return c
}

// Table returns the table of the model.
func (s *Spec) Table() string { return s.table }

// Allows reports whether column may be sorted by (a real column, not an alias).
func (s *Spec) Allows(column string) bool { return s.allowed.allows(column) }

// FirstColumn returns the first listed sortable column, used by DefaultFirstColumn.
func (s *Spec) FirstColumn() (string, bool) {
	if s.allowed.hasList && len(s.allowed.list) > 0 {
		return s.allowed.list[0], true
	}

	return "", false
}

// Input is the sort and direction of a request, as the user sent them.
type Input struct {
	Sort      string
	Direction string
}

// Plan resolves a request into a plan: the join, the ORDER BY or the hook to
// call. Without a sort the plan is empty. A direction that is not asc or desc
// becomes opts.DefaultDirection. A column that is neither allowed nor an alias
// plans no ordering (and no join), like the PHP scope.
//
// The error wraps [ErrMalformedSort] (code 0), [ErrUnknownRelation] (code 1) or
// [ErrNotJoinable] (code 2).
func (s *Spec) Plan(in Input, opts Options) (Plan, error) {
	if in.Sort == "" {
		return Plan{}, nil
	}

	direction, ok := ParseDirection(in.Direction)
	if !ok {
		direction = opts.DefaultDirection
	}
	if direction == "" {
		direction = Asc
	}

	relationName, column, hasRelation, err := splitSort(in.Sort, opts.URIRelationColumnSeparator)
	if err != nil {
		return Plan{}, err
	}

	plan := Plan{Direction: direction}
	allowedColumns, orderTable := s.allowed, s.table

	if hasRelation {
		relation, err := s.relationNamed(relationName)
		if err != nil {
			return Plan{}, err
		}
		join, err := s.join(relation, opts)
		if err != nil {
			return Plan{}, err
		}
		plan.Join = &join
		allowedColumns, orderTable = relation.allowed, join.Name()
	} else {
		column = in.Sort
	}

	switch {
	case contains(s.hooks, in.Sort):
		plan.Hook = in.Sort
	case contains(allowedColumns.aliases, column):
		plan.Order = &OrderTerm{Column: column, Direction: direction}
	case allowedColumns.allows(column):
		plan.Order = &OrderTerm{Table: orderTable, Column: column, Direction: direction}
	default:
		// Nothing to order by: do not join a table for it either.
		plan.Join = nil
	}

	return plan, nil
}

func (s *Spec) relationNamed(name string) (*Relation, error) {
	if !isIdentifier(name) {
		return nil, unknownRelation(name)
	}
	for _, r := range s.relations {
		if r.name == name {
			return r, nil
		}
	}

	return nil, unknownRelation(name)
}

func (s *Spec) join(r *Relation, opts Options) (JoinPlan, error) {
	if r.unsupported != "" {
		return JoinPlan{}, notJoinable(r.name, r.label())
	}

	// A self-referencing relation joins an alias of the table, never the base
	// table: where clauses and global scopes written against "table.column"
	// must keep filtering the listed rows.
	name, alias := r.relatedTable, ""
	if r.relatedTable == s.table {
		name = "sortable_" + s.table
		alias = name
	}
	related := func(c string) ColumnRef { return ColumnRef{Table: name, Column: c} }
	parent := func(c string) ColumnRef { return ColumnRef{Table: s.table, Column: c} }

	var on []JoinOn
	switch r.kind {
	case KindHasOne:
		on = []JoinOn{{Left: parent(r.otherKey), Right: related(r.foreignKey)}}
	case KindBelongsTo:
		on = []JoinOn{{Left: parent(r.foreignKey), Right: related(r.otherKey)}}
	case KindMorphOne:
		on = []JoinOn{
			{Left: parent(r.otherKey), Right: related(r.foreignKey)},
			{Left: related(r.morphType), Value: r.morphClass, IsValue: true},
		}
	}

	joinType := opts.JoinType
	if joinType == "" {
		joinType = JoinLeft
	}

	return JoinPlan{Type: joinType, Table: r.relatedTable, Alias: alias, On: on}, nil
}

// splitSort splits sort at the relation separator: no separator gives
// hasRelation false, exactly one gives (relation, column), more is malformed.
func splitSort(sort, separator string) (relation, column string, hasRelation bool, err error) {
	if separator == "" || !strings.Contains(sort, separator) {
		return "", "", false, nil
	}
	parts := strings.Split(sort, separator)
	if len(parts) != 2 {
		return "", "", false, malformed(sort)
	}

	return parts[0], parts[1], true, nil
}

func isIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_'
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}

	return true
}
