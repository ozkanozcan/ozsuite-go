package lighthouse_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
	_ "modernc.org/sqlite"
)

// countingQuerier counts the statements sent outside of transactions.
type countingQuerier struct {
	db      *sql.DB
	queries atomic.Int64
	log     []string
}

func (q *countingQuerier) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	q.queries.Add(1)
	q.log = append(q.log, query)
	return q.db.QueryContext(ctx, query, args...)
}

func (q *countingQuerier) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	q.queries.Add(1)
	q.log = append(q.log, query)
	return q.db.ExecContext(ctx, query, args...)
}

func (q *countingQuerier) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	return q.db.BeginTx(ctx, opts)
}

const tables = `
create table users (
    id integer primary key autoincrement,
    name varchar not null,
    email varchar not null unique,
    password varchar not null,
    created_at datetime,
    updated_at datetime
);
create table posts (
    id integer primary key autoincrement,
    user_id integer not null,
    title varchar not null,
    body text,
    votes integer not null default 0,
    published boolean not null default 0,
    status varchar not null default 'draft',
    created_at datetime,
    updated_at datetime
);
create table roles (
    id integer primary key autoincrement,
    name varchar not null
);
create table role_user (
    user_id integer not null,
    role_id integer not null
);
`

// Users 1 (Taylor), 2 (Abigail), 3 (Admin); posts 1-4; roles on users 1 and 2.
const seed = `
insert into users (name, email, password, created_at, updated_at) values
    ('Taylor', 'taylor@example.com', 'x', '2025-01-02 03:04:05', '2025-01-02 03:04:05'),
    ('Abigail', 'abigail@example.com', 'x', '2025-01-02 03:04:05', '2025-01-02 03:04:05'),
    ('Admin', 'admin@example.com', 'x', '2025-01-02 03:04:05', '2025-01-02 03:04:05');
insert into posts (user_id, title, body, votes, published, status, created_at, updated_at) values
    (1, 'Go tips', 'Share memory by communicating', 10, 1, 'published', '2025-03-01 10:00:00', '2025-03-01 10:00:00'),
    (1, 'Laravel news', null, 5, 0, 'draft', '2025-04-01 10:00:00', '2025-04-01 10:00:00'),
    (2, 'GraphQL 101', 'Schemas', 20, 1, 'published', '2026-01-01 10:00:00', '2026-01-01 10:00:00'),
    (2, '  Spaced  ', 'Trim me', 1, 0, 'draft', '2026-02-01 10:00:00', '2026-02-01 10:00:00');
insert into roles (name) values ('editor'), ('author');
insert into role_user (user_id, role_id) values (1, 1), (1, 2), (2, 2);
`

// openDB opens a seeded in-memory SQLite database.
func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range strings.Split(tables+seed, ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%v: %s", err, statement)
		}
	}
	return db
}

// testUser is the signed-in user type of the tests.
type testUser struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// registrations adds the Go functions the test schema references.
func registrations(b *lighthouse.Builder) *lighthouse.Builder {
	return b.
		Resolver("Secret", func(p lighthouse.ResolveParams) (any, error) { return "s3cret", nil }).
		Resolver("Hello", func(p lighthouse.ResolveParams) (any, error) {
			return fmt.Sprintf("Hello, %v!", p.Args["name"]), nil
		}).
		Resolver("Fail", func(p lighthouse.ResolveParams) (any, error) {
			return nil, errors.New("database exploded")
		}).
		Resolver("ClientFail", func(p lighthouse.ResolveParams) (any, error) {
			return nil, lighthouse.NewClientError("Try again tomorrow.")
		}).
		Resolver("WriteThenFail", func(p lighthouse.ResolveParams) (any, error) {
			if _, err := p.Source().Create(p.Context, "roles", "id", lighthouse.Row{"name": p.Args["name"]}); err != nil {
				return nil, err
			}
			return nil, lighthouse.NewClientError("Rolled back.")
		}).
		Scalar("Email", lighthouse.Scalar{ParseValue: func(v any) (any, error) {
			if s, ok := v.(string); ok && strings.Contains(s, "@") {
				return s, nil
			}
			return nil, errors.New("not an email address")
		}}).
		Method("User", "shout", func(ctx context.Context, root any, args map[string]any) (any, error) {
			row := root.(lighthouse.Row)
			return strings.ToUpper(row["name"].(string)), nil
		}).
		Scope("Post", "published", func(q *lighthouse.Query, value any) {
			q.WhereEq("published", true)
		}).
		QueryBuilder("MinVotes", func(q *lighthouse.Query, args map[string]any) {
			if min, ok := args["minVotes"].(int64); ok {
				q.Where(lighthouse.Compare{Column: "votes", Operator: lighthouse.OpGe, Value: min})
			}
			q.OrderBy("id", false)
		})
}

type env struct {
	t       *testing.T
	db      *sql.DB
	querier *countingQuerier
	server  *lighthouse.Server
}

// newEnv builds the test schema over a seeded database.
func newEnv(t *testing.T, configure ...func(*lighthouse.Config)) *env {
	t.Helper()
	db := openDB(t)
	querier := &countingQuerier{db: db}
	cfg := lighthouse.Config{
		SchemaPath: "testdata/graphql/schema.graphql",
		DataSource: lighthouse.NewSQLSource(querier, lighthouse.SQLOptions{
			Now: func() time.Time { return time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC) },
		}),
		Authenticator: lighthouse.AuthenticatorFunc(func(ctx context.Context, guards []string) (any, error) {
			return nil, nil
		}),
	}
	for _, fn := range configure {
		fn(&cfg)
	}
	server, err := registrations(lighthouse.New(cfg)).Build()
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, db: db, querier: querier, server: server}
}

// result is a decoded response.
type result struct {
	t    *testing.T
	raw  string
	body map[string]any
}

func decode(t *testing.T, data []byte) *result {
	t.Helper()
	var body map[string]any
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		t.Fatalf("invalid JSON %s: %v", data, err)
	}
	return &result{t: t, raw: string(data), body: body}
}

func (e *env) run(query string, vars ...map[string]any) *result {
	e.t.Helper()
	return e.runCtx(context.Background(), query, vars...)
}

func (e *env) runAs(user any, query string, vars ...map[string]any) *result {
	e.t.Helper()
	return e.runCtx(lighthouse.WithUser(context.Background(), user), query, vars...)
}

func (e *env) runCtx(ctx context.Context, query string, vars ...map[string]any) *result {
	e.t.Helper()
	req := lighthouse.Request{Query: query}
	if len(vars) > 0 {
		req.Variables = vars[0]
	}
	data, err := json.Marshal(e.server.Execute(ctx, req))
	if err != nil {
		e.t.Fatal(err)
	}
	return decode(e.t, data)
}

// get reads a dotted path such as "data.users.0.name".
func (r *result) get(path string) any {
	var current any = r.body
	for _, segment := range strings.Split(path, ".") {
		switch c := current.(type) {
		case map[string]any:
			current = c[segment]
		case []any:
			i, err := strconv.Atoi(segment)
			if err != nil || i >= len(c) {
				return nil
			}
			current = c[i]
		default:
			return nil
		}
	}
	return current
}

// json renders a path as compact JSON.
func (r *result) json(path string) string {
	data, _ := json.Marshal(r.get(path))
	return string(data)
}

func (r *result) ok() *result {
	r.t.Helper()
	if errs := r.body["errors"]; errs != nil {
		r.t.Fatalf("unexpected errors: %s", r.raw)
	}
	return r
}

// equal compares a path with expected JSON.
func (r *result) equal(path, expected string) *result {
	r.t.Helper()
	var want any
	dec := json.NewDecoder(strings.NewReader(expected))
	dec.UseNumber()
	if err := dec.Decode(&want); err != nil {
		r.t.Fatalf("bad expected JSON %s: %v", expected, err)
	}
	wantJSON, _ := json.Marshal(want)
	if got := r.json(path); got != string(wantJSON) {
		r.t.Fatalf("%s:\n got  %s\n want %s\nfull: %s", path, got, wantJSON, r.raw)
	}
	return r
}

// errorMessage asserts the first error's message.
func (r *result) errorMessage(message string) *result {
	r.t.Helper()
	if got, _ := r.get("errors.0.message").(string); got != message {
		r.t.Fatalf("error message:\n got  %q\n want %q\nfull: %s", got, message, r.raw)
	}
	return r
}

// validationKeys asserts the keys of extensions.validation of the first error.
func (r *result) validationKeys(keys ...string) *result {
	r.t.Helper()
	validation, _ := r.get("errors.0.extensions.validation").(map[string]any)
	if len(validation) != len(keys) {
		r.t.Fatalf("validation keys: got %v, want %v; full: %s", validation, keys, r.raw)
	}
	for _, key := range keys {
		if _, ok := validation[key]; !ok {
			r.t.Fatalf("validation key %q missing; full: %s", key, r.raw)
		}
	}
	return r
}

// ids returns the id field of every item of a list path.
func (r *result) ids(path string) string {
	items, _ := r.get(path).([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		row, _ := item.(map[string]any)
		out = append(out, fmt.Sprint(row["id"]))
	}
	return strings.Join(out, ",")
}

func (r *result) idsEqual(path, expected string) *result {
	r.t.Helper()
	if got := r.ids(path); got != expected {
		r.t.Fatalf("%s ids: got %q, want %q; full: %s", path, got, expected, r.raw)
	}
	return r
}

// scalar runs a single-row query against the database.
func (e *env) scalar(query string, args ...any) any {
	e.t.Helper()
	var value any
	if err := e.db.QueryRow(query, args...).Scan(&value); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	return lighthouse.NormalizeValue(value)
}

// configT shortens lighthouse.Config in test options.
type configT = lighthouse.Config
