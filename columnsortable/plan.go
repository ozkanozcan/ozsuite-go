package columnsortable

// ColumnRef is a column with the table (or alias) it is read from.
type ColumnRef struct {
	Table, Column string
}

// Qualified returns table.column.
func (c ColumnRef) Qualified() string { return c.Table + "." + c.Column }

// JoinOn is one condition of a join: Left = Right, or, when Right is empty,
// Left = Value (the type column of a morph relation).
type JoinOn struct {
	Left  ColumnRef
	Right ColumnRef
	Value string
	// IsValue reports whether the condition compares Left with Value.
	IsValue bool
}

// JoinPlan is the join a relation sort needs.
type JoinPlan struct {
	// Type is left or inner.
	Type JoinType
	// Table is the related table.
	Table string
	// Alias is the alias of the related table in a self-join (sortable_<table>),
	// empty otherwise.
	Alias string
	// On are the conditions, all joined with and.
	On []JoinOn
}

// Name returns the name the joined table has in the query: the alias or the table.
func (j JoinPlan) Name() string {
	if j.Alias != "" {
		return j.Alias
	}

	return j.Table
}

// Source returns what to join: "table" or "table as alias".
func (j JoinPlan) Source() string {
	if j.Alias != "" {
		return j.Table + " as " + j.Alias
	}

	return j.Table
}

// OrderTerm is one ORDER BY term.
type OrderTerm struct {
	// Table qualifies the column. Empty for an alias ($sortableAs), which is
	// ordered as it is.
	Table     string
	Column    string
	Direction Direction
}

// Qualified returns table.column, or the bare alias.
func (o OrderTerm) Qualified() string {
	if o.Table == "" {
		return o.Column
	}

	return o.Table + "." + o.Column
}

// Plan is what a request asks the query to do, as plain data. The Laravel Go
// adapter applies it to a model query; other code can turn it into SQL of its own.
type Plan struct {
	// Join is added before ordering, for a relation column. Nil otherwise.
	Join *JoinPlan
	// Order is the ordering, unless a hook takes over. Nil otherwise.
	Order *OrderTerm
	// Hook is the sort parameter whose hook must be called with Direction.
	Hook string
	// Direction is the direction after validation.
	Direction Direction
}

// IsEmpty reports whether the plan changes nothing.
func (p Plan) IsEmpty() bool { return p.Join == nil && p.Order == nil && p.Hook == "" }
