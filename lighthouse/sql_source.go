package lighthouse

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Querier is the part of a database handle that SQLSource needs. *sql.DB, *sql.Tx and *sql.Conn
// implement it; an adapter can plug in another handle.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// TxQuerier is a Querier bound to a transaction.
type TxQuerier interface {
	Querier
	Commit() error
	Rollback() error
}

// Beginner is implemented by a Querier that starts transactions as TxQueriers. SQLSource also
// recognizes BeginTx(ctx, *sql.TxOptions) (*sql.Tx, error), as *sql.DB and *sql.Conn have it.
type Beginner interface {
	BeginQuerier(ctx context.Context) (TxQuerier, error)
}

type sqlTxBeginner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// SQLOptions configures a SQLSource.
type SQLOptions struct {
	// Dialect is the SQL flavor; the zero value is SQLite.
	Dialect Dialect
	// Now returns the time written to created_at and updated_at; the default is time.Now in UTC.
	Now func() time.Time
	// DisableTimestamps stops filling created_at and updated_at on create and update.
	DisableTimestamps bool
}

// SQLSource is a DataSource on database/sql. It fills created_at and updated_at like Eloquent when
// a table has those columns, and runs transactions when its Querier can begin them.
type SQLSource struct {
	q       Querier
	opts    SQLOptions
	columns *sync.Map // table -> map[string]bool
}

var (
	_ DataSource = (*SQLSource)(nil)
	_ Transactor = (*SQLSource)(nil)
)

// NewSQLSource returns a SQLSource that sends its queries through q.
func NewSQLSource(q Querier, opts SQLOptions) *SQLSource {
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}
	return &SQLSource{q: q, opts: opts, columns: &sync.Map{}}
}

// Querier returns the handle the source sends queries through.
func (s *SQLSource) Querier() Querier { return s.q }

// Dialect returns the source's dialect.
func (s *SQLSource) Dialect() Dialect { return s.opts.Dialect }

// WithQuerier returns a source with the same options that sends its queries through q, such as a
// transaction of the original handle.
func (s *SQLSource) WithQuerier(q Querier) *SQLSource {
	return &SQLSource{q: q, opts: s.opts, columns: s.columns}
}

// Transaction runs fn in a database transaction when the Querier can begin one (Beginner, or
// BeginTx as on *sql.DB), committing when fn succeeds and rolling back otherwise. Inside a
// transaction, or with a Querier that cannot begin one, fn runs on the source itself.
func (s *SQLSource) Transaction(ctx context.Context, fn func(ctx context.Context, tx DataSource) error) (err error) {
	var tx TxQuerier
	switch b := s.q.(type) {
	case Beginner:
		tx, err = b.BeginQuerier(ctx)
	case sqlTxBeginner:
		tx, err = b.BeginTx(ctx, nil)
	default:
		return fn(ctx, s)
	}
	if err != nil {
		return err
	}
	inner := s.WithQuerier(tx)
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
				err = errors.Join(err, rollbackErr)
			}
			return
		}
		err = tx.Commit()
	}()
	return fn(WithDataSource(ctx, inner), inner)
}

// Select runs the query and returns its rows.
func (s *SQLSource) Select(ctx context.Context, q Query) ([]Row, error) {
	query, args, err := buildSelect(s.opts.Dialect, q)
	if err != nil {
		return nil, err
	}
	return s.query(ctx, query, args)
}

// Aggregate computes an aggregate over the rows the query matches.
func (s *SQLSource) Aggregate(ctx context.Context, q Query, agg Aggregate) ([]AggregateRow, error) {
	query, args, err := buildAggregate(s.opts.Dialect, q, agg)
	if err != nil {
		return nil, err
	}
	rows, err := s.query(ctx, query, args)
	if err != nil {
		return nil, err
	}
	out := make([]AggregateRow, len(rows))
	for i, row := range rows {
		out[i] = AggregateRow{Group: row["lighthouse_group"], Value: row["lighthouse_aggregate"]}
	}
	return out, nil
}

// Create inserts a row, filling created_at and updated_at when the table has them, and returns the
// stored row.
func (s *SQLSource) Create(ctx context.Context, table, key string, values Row) (Row, error) {
	values = copyRow(values)
	if err := s.stamp(ctx, table, values, "created_at", "updated_at"); err != nil {
		return nil, err
	}
	id, hasID := values[key]
	if hasID && id == nil {
		delete(values, key)
		hasID = false
	}
	switch {
	case hasID:
		query, args := buildInsert(s.opts.Dialect, table, values, "")
		if _, err := s.q.ExecContext(ctx, query, args...); err != nil {
			return nil, err
		}
	case s.opts.Dialect == Postgres:
		query, args := buildInsert(s.opts.Dialect, table, values, key)
		rows, err := s.query(ctx, query, args)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("lighthouse: insert into %s returned no key", table)
		}
		id = rows[0][key]
	default:
		query, args := buildInsert(s.opts.Dialect, table, values, "")
		result, err := s.q.ExecContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		last, err := result.LastInsertId()
		if err != nil {
			return nil, err
		}
		id = last
	}
	return s.find(ctx, table, key, id)
}

// Update changes the row whose key equals id, filling updated_at when the table has it, and returns
// the stored row, or nil when the row does not exist.
func (s *SQLSource) Update(ctx context.Context, table, key string, id any, values Row) (Row, error) {
	existing, err := s.find(ctx, table, key, id)
	if err != nil || existing == nil {
		return nil, err
	}
	values = copyRow(values)
	delete(values, key)
	if len(values) > 0 {
		if err := s.stamp(ctx, table, values, "updated_at"); err != nil {
			return nil, err
		}
		query, args, err := buildUpdate(s.opts.Dialect, table, values, []Condition{Eq(key, id)})
		if err != nil {
			return nil, err
		}
		if _, err := s.q.ExecContext(ctx, query, args...); err != nil {
			return nil, err
		}
	}
	return s.find(ctx, table, key, existing[key])
}

// Delete removes the rows the query matches and returns them.
func (s *SQLSource) Delete(ctx context.Context, q Query) ([]Row, error) {
	rows, err := s.Select(ctx, q)
	if err != nil || len(rows) == 0 {
		return rows, err
	}
	query, args, err := buildDelete(s.opts.Dialect, q.Table, q.Conditions)
	if err != nil {
		return nil, err
	}
	if _, err := s.q.ExecContext(ctx, query, args...); err != nil {
		return nil, err
	}
	return rows, nil
}

// Insert inserts a row without reading it back.
func (s *SQLSource) Insert(ctx context.Context, table string, values Row) error {
	query, args := buildInsert(s.opts.Dialect, table, values, "")
	_, err := s.q.ExecContext(ctx, query, args...)
	return err
}

func (s *SQLSource) find(ctx context.Context, table, key string, id any) (Row, error) {
	rows, err := s.Select(ctx, Query{Table: table, Conditions: []Condition{Eq(key, id)}, Limit: 1})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// stamp sets the given timestamp columns that the table has and values does not set.
func (s *SQLSource) stamp(ctx context.Context, table string, values Row, columns ...string) error {
	if s.opts.DisableTimestamps {
		return nil
	}
	known, err := s.tableColumns(ctx, table)
	if err != nil {
		return err
	}
	now := s.opts.Now().Format(DateTimeFormat)
	for _, column := range columns {
		if _, set := values[column]; !set && known[column] {
			values[column] = now
		}
	}
	return nil
}

// tableColumns reads and caches the column names of a table.
func (s *SQLSource) tableColumns(ctx context.Context, table string) (map[string]bool, error) {
	if found, ok := s.columns.Load(table); ok {
		return found.(map[string]bool), nil
	}
	rows, err := s.q.QueryContext(ctx, "select * from "+s.opts.Dialect.quote(table)+" where 1 = 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(names))
	for _, name := range names {
		known[name] = true
	}
	s.columns.Store(table, known)
	return known, rows.Err()
}

func (s *SQLSource) query(ctx context.Context, query string, args []any) ([]Row, error) {
	rows, err := s.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return ScanRows(rows)
}

// ScanRows reads every row of rows into Rows with normalized values.
func ScanRows(rows *sql.Rows) ([]Row, error) {
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rows.Next() {
		values := make([]any, len(names))
		pointers := make([]any, len(names))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := make(Row, len(names))
		for i, name := range names {
			row[name] = NormalizeValue(values[i])
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// NormalizeValue maps a driver value to string, int64, float64, bool, time.Time or nil.
func NormalizeValue(v any) any {
	switch x := v.(type) {
	case nil, string, int64, float64, bool, time.Time:
		return x
	case []byte:
		return string(x)
	case int:
		return int64(x)
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case uint8:
		return int64(x)
	case uint16:
		return int64(x)
	case uint32:
		return int64(x)
	case uint:
		return int64(x)
	case uint64:
		if i, ok := toInt64(x); ok {
			return i
		}
		return fmt.Sprint(x)
	case float32:
		return float64(x)
	case *time.Time:
		if x == nil {
			return nil
		}
		return *x
	}
	return v
}

func copyRow(row Row) Row {
	out := make(Row, len(row))
	for k, v := range row {
		out[k] = v
	}
	return out
}

// Now returns the time SQLSource writes to timestamp columns.
func (s *SQLSource) Now() time.Time { return s.opts.Now() }
