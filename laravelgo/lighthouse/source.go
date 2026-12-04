package lighthouse

import (
	"context"
	"database/sql"

	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
	"go.laravel.com/db"
)

// dbQuerier sends the core's SQL through the connection of the context it is called with: the
// request's connection, or the transaction of an enclosing db.Transaction or RefreshDatabase.
type dbQuerier struct{}

func (dbQuerier) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return db.From(ctx).QueryContext(ctx, query, args...)
}

func (dbQuerier) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return db.From(ctx).ExecContext(ctx, query, args...)
}

// BeginQuerier starts a transaction (a savepoint inside one) for transactional mutations. The core
// then runs the mutation on the returned handle, so DataSourceFrom inside it uses the transaction.
func (dbQuerier) BeginQuerier(ctx context.Context) (core.TxQuerier, error) {
	tx, err := db.From(ctx).Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &dbTx{tx: tx, ctx: ctx}, nil
}

// dbTx is a core.TxQuerier on a Laravel Go transaction.
type dbTx struct {
	tx  *db.DB
	ctx context.Context
}

func (t *dbTx) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(ctx, query, args...)
}

func (t *dbTx) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(ctx, query, args...)
}

func (t *dbTx) Commit() error { return t.tx.Commit(t.ctx) }

func (t *dbTx) Rollback() error { return t.tx.Rollback(context.WithoutCancel(t.ctx)) }

// dialect maps the framework's dialect to the core's.
func dialect(d db.Dialect) core.Dialect {
	switch d {
	case db.Postgres:
		return core.Postgres
	case db.MySQL, db.MariaDB:
		return core.MySQL
	}
	return core.SQLite
}

// sourceFor returns the core data source for a dialect. One source per dialect is shared by all
// requests, so the core's column cache is shared too.
func (rt *runtime) sourceFor(d db.Dialect) *core.SQLSource {
	key := dialect(d)
	if found, ok := rt.sources.Load(key); ok {
		return found.(*core.SQLSource)
	}
	created := core.NewSQLSource(dbQuerier{}, core.SQLOptions{Dialect: key})
	actual, _ := rt.sources.LoadOrStore(key, created)
	return actual.(*core.SQLSource)
}
