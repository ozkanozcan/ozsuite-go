package nestedset

import (
	"context"
	"flag"
	"fmt"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// Package installs the nestedset:check and nestedset:fix console commands. Add
// it to laravel.Options.Packages. The model functions of this package work
// without installing it.
type Package struct{}

// New returns the package.
func New() *Package { return &Package{} }

// Register adds the commands. It is safe to call more than once.
func (*Package) Register(app *laravel.Registrar) error {
	app.Commands(&checkCommand{}, &fixCommand{})
	return nil
}

// target is the tree a command works on.
type tableFlags struct {
	key   string
	scope string
}

func (f *tableFlags) bind(flags *flag.FlagSet) {
	flags.StringVar(&f.key, "key", "id", "Primary key `column` of the table")
	flags.StringVar(&f.scope, "scope", "", "Comma separated `column=value` pairs that select one tree (value null means NULL)")
}

// spec builds the spec of the table named by the first argument.
func (f *tableFlags) spec(cons *console.Console) (spec, error) {
	if len(cons.Args) == 0 || strings.TrimSpace(cons.Args[0]) == "" {
		return spec{}, fmt.Errorf("the TABLE argument is required")
	}
	scope, err := parseScope(f.scope)
	if err != nil {
		return spec{}, err
	}
	s := spec{table: strings.TrimSpace(cons.Args[0]), key: f.key, scope: scope}
	return s, s.validate()
}

// parseScope parses "menu_id=1,lang=en". Integers and null are typed, anything
// else is text.
func parseScope(value string) ([]Scope, error) {
	var out []Scope
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		column, v, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(column) == "" {
			return nil, fmt.Errorf("the scope %q is not column=value", part)
		}
		sc := Scope{Column: strings.TrimSpace(column), Value: strings.TrimSpace(v)}
		switch {
		case strings.EqualFold(strings.TrimSpace(v), "null"):
			sc.Value = nil
		default:
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				sc.Value = n
			}
		}
		out = append(out, sc)
	}
	return out, nil
}

var tableArgument = []laravel.Argument{{Name: "TABLE", Description: "Table that holds the nested set"}}

type checkCommand struct{ tableFlags }

func (*checkCommand) Name() string { return "nestedset:check" }
func (*checkCommand) Description() string {
	return "Count the inconsistencies of a nested set table"
}
func (*checkCommand) Arguments() []laravel.Argument { return tableArgument }
func (c *checkCommand) Flags(flags *flag.FlagSet)   { c.bind(flags) }

func (c *checkCommand) Run(ctx context.Context, cons *console.Console) error {
	s, err := c.spec(cons)
	if err != nil {
		return err
	}
	nodes, err := s.nodes(ctx)
	if err != nil {
		return err
	}
	e := checkNodes(nodes)
	cons.Table([]string{"Check", "Errors"}, [][]string{
		{"oddness", strconv.Itoa(e.Oddness)},
		{"duplicates", strconv.Itoa(e.Duplicates)},
		{"wrong_parent", strconv.Itoa(e.WrongParent)},
		{"missing_parent", strconv.Itoa(e.MissingParent)},
	})
	if e.IsBroken() {
		return &console.ExitError{Code: 1, Err: fmt.Errorf("the tree of %s has %d errors, run nestedset:fix %s", s.table, e.Total(), s.table)}
	}
	cons.Successf("The tree of %s is consistent (%d nodes)", s.table, len(nodes))
	return nil
}

type fixCommand struct{ tableFlags }

func (*fixCommand) Name() string { return "nestedset:fix" }
func (*fixCommand) Description() string {
	return "Rebuild _lft and _rgt of a table from its parent_id column"
}
func (*fixCommand) Arguments() []laravel.Argument { return tableArgument }
func (c *fixCommand) Flags(flags *flag.FlagSet)   { c.bind(flags) }

func (c *fixCommand) Run(ctx context.Context, cons *console.Console) error {
	s, err := c.spec(cons)
	if err != nil {
		return err
	}
	changed, err := s.fix(ctx, nil)
	if err != nil {
		return err
	}
	cons.Successf("Fixed the tree of %s: %d rows changed", s.table, changed)
	return nil
}
