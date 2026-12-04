package lighthouse

import "context"

// Row is a database row, or any record a resolver returns: column or attribute names mapped to values.
type Row = map[string]any

// DataSource runs the queries and writes that directives build. SQLSource implements it on
// database/sql; implement it yourself to serve a schema from another store.
//
// Rows hold normalized values: string, int64, float64, bool, time.Time or nil.
type DataSource interface {
	// Select returns every row the query matches, in order.
	Select(ctx context.Context, q Query) ([]Row, error)

	// Aggregate computes an aggregate over the rows the query matches (ignoring its order, limit and
	// offset). Without GroupBy the result has one row whose Group is nil.
	Aggregate(ctx context.Context, q Query, agg Aggregate) ([]AggregateRow, error)

	// Create inserts a row into table and returns it as stored. key is the primary key column; when
	// values has no key the store generates one.
	Create(ctx context.Context, table, key string, values Row) (Row, error)

	// Update changes the row of table whose key column equals id and returns it as stored, or nil
	// when no such row exists.
	Update(ctx context.Context, table, key string, id any, values Row) (Row, error)

	// Delete removes the rows the query matches and returns them as they were.
	Delete(ctx context.Context, q Query) ([]Row, error)

	// Insert inserts a row without reading it back, such as a pivot row.
	Insert(ctx context.Context, table string, values Row) error
}

// Transactor is implemented by a DataSource that can run work atomically. fn receives a DataSource
// bound to the transaction; when fn returns an error everything it wrote is rolled back.
//
// Mutation root fields run in a transaction when the request's DataSource implements Transactor,
// unless Config.DisableTransactionalMutations is set.
type Transactor interface {
	Transaction(ctx context.Context, fn func(ctx context.Context, tx DataSource) error) error
}
