package lighthouse

import "strings"

// Operator is a comparison operator, as @where(operator: "...") names it.
type Operator string

// The comparison operators a DataSource must understand.
const (
	OpEq      Operator = "="
	OpNe      Operator = "!="
	OpLt      Operator = "<"
	OpLe      Operator = "<="
	OpGt      Operator = ">"
	OpGe      Operator = ">="
	OpLike    Operator = "like"
	OpNotLike Operator = "not like"
)

// ParseOperator parses a Laravel operator string such as "=", "<>" or "like".
func ParseOperator(value string) (Operator, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "=", "==":
		return OpEq, true
	case "!=", "<>":
		return OpNe, true
	case "<":
		return OpLt, true
	case "<=":
		return OpLe, true
	case ">":
		return OpGt, true
	case ">=":
		return OpGe, true
	case "like", "ilike":
		return OpLike, true
	case "not like", "not ilike":
		return OpNotLike, true
	}
	return "", false
}

// DatePart is the part of a date column that @where(clause: "whereYear") and friends compare.
type DatePart string

// The date parts of whereDate, whereYear, whereMonth, whereDay and whereTime.
const (
	PartDate  DatePart = "date"
	PartYear  DatePart = "year"
	PartMonth DatePart = "month"
	PartDay   DatePart = "day"
	PartTime  DatePart = "time"
)

// Condition is a filter on a query. The concrete types are Compare, In, Between, Null, All, Any,
// Not, InQuery and JSONContains.
type Condition interface {
	isCondition()
}

// Compare is "column <op> value", or a date part of the column. A nil value with OpEq or OpNe means
// "is null" or "is not null".
type Compare struct {
	Column   string
	Operator Operator
	Value    any
	Part     DatePart
}

// In is "column in (values)", or "not in" when Negate is set.
type In struct {
	Column string
	Values []any
	Negate bool
}

// Between is "column between low and high", or "not between" when Negate is set.
type Between struct {
	Column    string
	Low, High any
	Negate    bool
}

// Null is "column is null", or "is not null" when Negate is set.
type Null struct {
	Column string
	Negate bool
}

// All matches when every condition matches.
type All []Condition

// Any matches when at least one condition matches.
type Any []Condition

// Not matches when the inner condition does not match.
type Not struct {
	Condition Condition
}

// InQuery is "column in (select Select from Query)", or "not in" when Negate is set. It expresses
// relation existence (whereHas): the subquery's order, limit and offset are ignored. With Count set,
// the subquery is grouped by Select and keeps the groups whose number of rows compares with
// Count.Value.
type InQuery struct {
	Column string
	Select string
	Query  Query
	Count  *CountCompare
	Negate bool
}

// CountCompare compares the number of rows of a group, as in "having count(*) >= 2".
type CountCompare struct {
	Operator Operator
	Value    int
}

// JSONContains matches rows whose JSON column contains the value (Laravel's whereJsonContains). A
// list value matches when every item is contained. Column may name a path inside the JSON with
// "->", such as "options->languages".
type JSONContains struct {
	Column string
	Value  any
}

func (Compare) isCondition()      {}
func (In) isCondition()           {}
func (Between) isCondition()      {}
func (Null) isCondition()         {}
func (All) isCondition()          {}
func (Any) isCondition()          {}
func (Not) isCondition()          {}
func (InQuery) isCondition()      {}
func (JSONContains) isCondition() {}

// Eq is a shortcut for Compare{Column: column, Operator: OpEq, Value: value}.
func Eq(column string, value any) Condition {
	return Compare{Column: column, Operator: OpEq, Value: value}
}

// Order is one sort order of a query.
type Order struct {
	Column     string
	Descending bool
}

// Query describes a query on one table: the rows that match every condition, in order, with an
// optional limit and offset. Directives build it and a DataSource runs it.
type Query struct {
	Table      string
	Conditions []Condition
	Orders     []Order
	// Limit is the maximum number of rows; 0 means no limit.
	Limit int
	// Offset is the number of rows to skip.
	Offset int
}

// NewQuery returns a query on every row of a table.
func NewQuery(table string) *Query {
	return &Query{Table: table}
}

// Where adds a condition.
func (q *Query) Where(condition Condition) *Query {
	q.Conditions = append(q.Conditions, condition)
	return q
}

// WhereEq adds "column = value".
func (q *Query) WhereEq(column string, value any) *Query {
	return q.Where(Eq(column, value))
}

// OrderBy adds a sort order.
func (q *Query) OrderBy(column string, descending bool) *Query {
	q.Orders = append(q.Orders, Order{Column: column, Descending: descending})
	return q
}

// Clone returns a copy whose slices can be changed without touching q.
func (q Query) Clone() Query {
	q.Conditions = append([]Condition(nil), q.Conditions...)
	q.Orders = append([]Order(nil), q.Orders...)
	return q
}

// AggregateFunc is an aggregate function, as @count and @aggregate use it.
type AggregateFunc string

// The aggregate functions a DataSource must understand.
const (
	AggCount         AggregateFunc = "count"
	AggCountDistinct AggregateFunc = "count_distinct"
	AggSum           AggregateFunc = "sum"
	AggAvg           AggregateFunc = "avg"
	AggMin           AggregateFunc = "min"
	AggMax           AggregateFunc = "max"
)

// Aggregate asks a DataSource for an aggregate over the rows of a query.
type Aggregate struct {
	// Function is the aggregate function.
	Function AggregateFunc
	// Column is the column to aggregate; "*" counts rows.
	Column string
	// GroupBy groups the result by this column when set.
	GroupBy string
}

// AggregateRow is one result of an aggregate: the group value (nil without GroupBy) and the result.
type AggregateRow struct {
	Group any
	Value any
}
