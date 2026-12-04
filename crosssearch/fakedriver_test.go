package crosssearch_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"sync"
)

// fake is a database/sql driver that records queries and returns canned rows.
type fake struct {
	mu      sync.Mutex
	queries []string
	args    [][]any
	rows    func(query string) ([]string, [][]driver.Value)
}

type fakeConn struct{ f *fake }

func (c fakeConn) Prepare(q string) (driver.Stmt, error) { return fakeStmt{c.f, q}, nil }
func (c fakeConn) Close() error                          { return nil }
func (c fakeConn) Begin() (driver.Tx, error)             { return nil, io.EOF }

type fakeStmt struct {
	f *fake
	q string
}

func (s fakeStmt) Close() error  { return nil }
func (s fakeStmt) NumInput() int { return -1 }
func (s fakeStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, io.EOF
}
func (s fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	s.f.queries = append(s.f.queries, s.q)
	a := make([]any, len(args))
	for i, v := range args {
		a[i] = v
	}
	s.f.args = append(s.f.args, a)
	cols, data := s.f.rows(s.q)
	return &fakeRows{cols: cols, data: data}, nil
}

type fakeRows struct {
	cols []string
	data [][]driver.Value
	i    int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.i >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.i])
	r.i++
	return nil
}

type fakeDriver struct{ f *fake }

func (d fakeDriver) Open(string) (driver.Conn, error) { return fakeConn{d.f}, nil }

var driverCount int

func newFakeDB(f *fake) *sql.DB {
	return sql.OpenDB(connector{f})
}

type connector struct{ f *fake }

func (c connector) Connect(context.Context) (driver.Conn, error) { return fakeConn{c.f}, nil }
func (c connector) Driver() driver.Driver                        { return fakeDriver{c.f} }
