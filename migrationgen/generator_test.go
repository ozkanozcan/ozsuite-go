package migrationgen_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	m "github.com/ozkanozcan/ozsuite-go/migrationgen"
)

func options() m.Options {
	return m.NewOptions(time.Date(2026, 12, 2, 9, 15, 30, 0, time.UTC))
}

func schemaFixture() *m.Schema {
	users := m.NewTable("users")
	id := m.NewColumn("id", m.Integer(m.SizeBig))
	id.Unsigned, id.AutoIncrement = true, true
	teamID := m.NewColumn("team_id", m.Integer(m.SizeBig))
	teamID.Unsigned = true
	visits := m.NewColumn("visits", m.Integer(m.SizeBig))
	visits.Default = m.IntegerDefault("5000000000")
	users.Columns = []m.Column{id, m.NewColumn("email", m.String(255)), teamID, visits}
	users.Indexes = []m.Index{
		m.NewIndex("", m.IndexPrimary, "id"),
		m.NewIndex("email_lookup", m.IndexUnique, "email"),
		m.NewIndex("users_team_id_email_index", m.IndexPlain, "team_id", "email"),
	}
	team := m.NewForeignKey([]string{"team_id"}, "teams", []string{"id"})
	team.Name = "users_team_fk"
	team.OnDelete = m.Cascade
	users.ForeignKeys = []m.ForeignKey{team}

	teams := m.NewTable("teams")
	teamsID := m.NewColumn("id", m.Integer(m.SizeBig))
	teamsID.Unsigned, teamsID.AutoIncrement = true, true
	teams.Columns = []m.Column{teamsID}

	return &m.Schema{
		Driver:   m.MySQL,
		Database: "crm",
		Tables:   []m.Table{teams, users},
		Views: []m.View{{
			Name:       "user_emails",
			Definition: "CREATE VIEW `user_emails` AS select `email` from `users`",
		}},
	}
}

func contents(t *testing.T, g *m.Generation, suffix string) string {
	t.Helper()

	for _, file := range g.Files {
		if strings.HasSuffix(file.Filename, suffix) {
			return file.Contents
		}
	}
	t.Fatalf("no file ends with %s", suffix)

	return ""
}

func mustGenerate(t *testing.T, opts m.Options, schema *m.Schema) *m.Generation {
	t.Helper()

	g, err := m.NewGenerator(opts).Generate(schema)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func assertContains(t *testing.T, text string, parts ...string) {
	t.Helper()

	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in:\n%s", part, text)
		}
	}
}

func TestItKeepsDatabaseNamesUnlessAskedNotTo(t *testing.T) {
	g := mustGenerate(t, options(), schemaFixture())
	users := contents(t, g, "_create_users_table.go")
	assertContains(t, users,
		`table.ID()`,
		`table.BigInteger("visits").Default(int64(5000000000))`,
		`table.Unique("email").Name("email_lookup")`,
		`table.Index("team_id", "email")`,
	)
	keys := contents(t, g, "_add_foreign_keys_to_users_table.go")
	assertContains(t, keys, `table.Foreign("team_id").References("teams", "id").Name("users_team_fk").CascadeOnDelete()`)

	opts := options()
	opts.DefaultIndexNames, opts.DefaultFKNames = true, true
	g = mustGenerate(t, opts, schemaFixture())
	assertContains(t, contents(t, g, "_create_users_table.go"), `table.String("email").Unique()`)
	if keys := contents(t, g, "_add_foreign_keys_to_users_table.go"); strings.Contains(keys, ".Name(") {
		t.Errorf("the foreign key keeps its name:\n%s", keys)
	}
}

func TestItDatesEachKindOneSecondApart(t *testing.T) {
	g := mustGenerate(t, options(), schemaFixture())
	var names []string
	for _, file := range g.Files {
		names = append(names, file.Filename)
	}
	want := []string{
		"2026_12_02_091530_create_teams_table.go",
		"2026_12_02_091530_create_users_table.go",
		"2026_12_02_091531_create_user_emails_view.go",
		"2026_12_02_091533_add_foreign_keys_to_users_table.go",
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("files\n got %v\nwant %v", names, want)
	}
	if g.Files[0].Name() != "2026_12_02_091530_create_teams_table" || g.Files[0].Function != "createTeamsTable" {
		t.Errorf("name %q, function %q", g.Files[0].Name(), g.Files[0].Function)
	}

	opts := options()
	opts.SkipViews, opts.SkipProcedures, opts.SkipForeignKeys = true, true, true
	if g := mustGenerate(t, opts, schemaFixture()); len(g.Files) != 2 {
		t.Errorf("%d files", len(g.Files))
	}
}

func TestItSquashesIntoOneFileNamedAfterTheDatabase(t *testing.T) {
	opts := options()
	opts.Squash = true
	g := mustGenerate(t, opts, schemaFixture())
	if len(g.Files) != 1 {
		t.Fatalf("%d files", len(g.Files))
	}
	squashed := g.Files[0]
	if squashed.Filename != "2026_12_02_091530_create_crm_table.go" || squashed.Kind != m.KindSquashedMigration {
		t.Errorf("%s, kind %v", squashed.Filename, squashed.Kind)
	}
	teams := strings.Index(squashed.Contents, `schema.Create(ctx, "teams"`)
	view := strings.Index(squashed.Contents, "CREATE VIEW")
	keys := strings.Index(squashed.Contents, `schema.Alter(ctx, "users"`)
	if teams < 0 || teams > view || view > keys {
		t.Errorf("order teams %d, view %d, keys %d:\n%s", teams, view, keys, squashed.Contents)
	}
	if !strings.HasSuffix(strings.TrimSpace(squashed.Contents), "}") || !strings.Contains(squashed.Contents, "return schema.Alter(") {
		t.Errorf("the last step does not end the function:\n%s", squashed.Contents)
	}
}

func TestItGuardsTablesWithHasTable(t *testing.T) {
	opts := options()
	opts.WithHasTable = true
	g := mustGenerate(t, opts, schemaFixture())
	users := contents(t, g, "_create_users_table.go")
	assertContains(t, users, `if exists, err := schema.HasTable(ctx, "users"); err != nil {`, "} else if !exists {", "\treturn nil\n}")
}

func TestItRejectsBadPatternsAndTemplates(t *testing.T) {
	opts := options()
	opts.Patterns.Table = "[datetime]_[name].php"
	if _, err := m.NewGenerator(opts).Generate(schemaFixture()); !errors.Is(err, m.ErrInvalidPattern) {
		t.Errorf("pattern error %v", err)
	}
	for _, pattern := range []string{"../[name].go", "[datetime]_x.go", "[datetime]_[name]"} {
		patterns := m.DefaultPatterns()
		patterns.View = pattern
		if err := patterns.Validate(); !errors.Is(err, m.ErrInvalidPattern) {
			t.Errorf("%q: %v", pattern, err)
		}
	}

	opts = options()
	opts.Template = "no placeholder"
	if _, err := m.NewGenerator(opts).Generate(schemaFixture()); !errors.Is(err, m.ErrInvalidTemplate) {
		t.Errorf("template error %v", err)
	}

	opts.Template = "package {{ package }}\n{{ use }}\nfunc {{ function }}(ctx context.Context) error {\n{{ up }}\n"
	if _, err := m.NewGenerator(opts).Generate(schemaFixture()); !errors.Is(err, m.ErrFormat) {
		t.Errorf("a template that does not parse: %v", err)
	}
}

func TestItUsesACustomTemplateAndPackage(t *testing.T) {
	opts := options()
	opts.Package = "db"
	opts.Template = "// Code generated from the legacy database.\npackage {{ package }}\n\n{{ use }}\n\nfunc {{ function }}(ctx context.Context) error {\n{{ up }}\n}\n"
	g := mustGenerate(t, opts, schemaFixture())
	assertContains(t, contents(t, g, "_create_teams_table.go"), "// Code generated from the legacy database.\npackage db\n")
}

func TestItWritesDefaultsAsGoLiterals(t *testing.T) {
	table := m.NewTable("settings")
	add := func(name string, typ m.ColumnType, value *m.DefaultValue) {
		column := m.NewColumn(name, typ)
		column.Default = value
		table.Columns = append(table.Columns, column)
	}
	add("label", m.String(255), m.TextDefault("say \"hi\"\n"))
	add("ratio", m.Decimal(5, 2), m.FloatDefault("0.50"))
	add("weight", m.Decimal(5, 2), m.FloatDefault("0.5"))
	add("code", m.String(255), m.FloatDefault("1.0"))
	add("enabled", m.Boolean(), m.BoolDefault(true))
	add("seen", m.Date(), m.CurrentTimestampDefault())
	add("opens", m.Time(m.NoPrecision, false), m.CurrentTimestampDefault())
	add("stamp", m.String(255), m.CurrentTimestampDefault())
	add("data", m.JSON(), m.ExpressionDefault("json_object('a', '{}')"))
	add("big", m.Integer(m.SizeBig), m.IntegerDefault("-5000000000"))
	add("huge", m.Decimal(30, 0), m.IntegerDefault("123456789012345678901234567890"))
	add("padded", m.Integer(m.SizeRegular), m.IntegerDefault("007"))
	add("question", m.String(255), m.ExpressionDefault("concat('a', '?')"))

	out, err := m.NewGenerator(options()).TableMigration(m.SQLite, &table)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, out,
		`table.String("label").Default("say \"hi\"\n")`,
		`table.Decimal("ratio", 5, 2).Default("0.50")`,
		`table.Decimal("weight", 5, 2).Default(0.5)`,
		`table.String("code").Default("1.0")`,
		`table.Boolean("enabled").Default(true)`,
		`table.Date("seen").UseCurrent()`,
		`table.Time("opens").Default(db.Raw("CURRENT_TIME"))`,
		`table.String("stamp").Default(db.Raw("CURRENT_TIMESTAMP"))`,
		`table.JSON("data").Default(db.Raw("(json_object('a', '{}'))"))`,
		`table.BigInteger("big").Default(int64(-5000000000))`,
		`table.Decimal("huge", 30, 0).Default("123456789012345678901234567890")`,
		`table.Integer("padded").Default("007")`,
		`table.String("question").Default(db.Raw("(concat('a', '?'))"))`,
		`"go.laravel.com/db"`,
	)

	pg, err := m.NewGenerator(options()).TableMigration(m.Postgres, &table)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, pg, `table.JSON("data").Default(db.Raw("json_object('a', '{}')"))`)
}

func TestItMergesTimestampsAndShortcutsOnlyWhenThePlainMethodsWouldDo(t *testing.T) {
	nullable := func(name string, typ m.ColumnType) m.Column {
		column := m.NewColumn(name, typ)
		column.Nullable = true
		return column
	}
	table := m.NewTable("posts")
	table.Columns = []m.Column{
		nullable("created_at", m.Timestamp(6)), nullable("updated_at", m.Timestamp(6)),
		nullable("deleted_at", m.Timestamp(m.NoPrecision)),
		nullable("remember_token", m.String(100)),
	}
	out, err := m.NewGenerator(options()).TableMigration(m.Postgres, &table)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, out, "table.Timestamps()", "table.SoftDeletes()", "table.RememberToken()")

	// The shortcuts return nothing to chain on, so anything extra keeps the
	// long form.
	commented := nullable("deleted_at", m.Timestamp(m.NoPrecision))
	commented.Comment = "when"
	table.Columns = []m.Column{
		nullable("created_at", m.Timestamp(0)), nullable("updated_at", m.Timestamp(0)),
		commented,
		nullable("remember_token", m.String(64)),
	}
	table.Indexes = []m.Index{m.NewIndex("posts_remember_token_index", m.IndexPlain, "remember_token")}
	out, err = m.NewGenerator(options()).TableMigration(m.Postgres, &table)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, out,
		`table.Timestamp("created_at").Precision(0).Nullable()`,
		`table.Timestamp("updated_at").Precision(0).Nullable()`,
		`table.Timestamp("deleted_at").Nullable().Comment("when")`,
		`table.String("remember_token").Length(64).Nullable().Index()`,
	)
}

func TestItAddsSetDefaultForeignKeysWithRawSQL(t *testing.T) {
	table := schemaFixture().Tables[1]
	table.ForeignKeys[0].OnUpdate = m.SetDefault
	g := mustGenerate(t, options(), &m.Schema{Driver: m.MySQL, Tables: []m.Table{table}})
	keys := contents(t, g, "_add_foreign_keys_to_users_table.go")
	assertContains(t, keys,
		"ALTER TABLE `users` ADD CONSTRAINT `users_team_fk` FOREIGN KEY (`team_id`) REFERENCES `teams` (`id`) ON DELETE CASCADE ON UPDATE SET DEFAULT",
		"db.Unprepared",
	)
	if strings.Contains(keys, "schema.Alter") {
		t.Errorf("the schema builder has no SET DEFAULT:\n%s", keys)
	}

	g = mustGenerate(t, options(), &m.Schema{Driver: m.SQLite, Tables: []m.Table{table}})
	assertContains(t, contents(t, g, "_add_foreign_keys_to_users_table.go"), `.CascadeOnDelete()`)
	if !hasNote(notesOf(g), "SET DEFAULT") {
		t.Errorf("notes %q", notesOf(g))
	}
}

func TestFunctionNamesAreUniqueAndValid(t *testing.T) {
	schema := &m.Schema{Driver: m.SQLite}
	for _, name := range []string{"user-profiles", "user_profiles", "User Profiles"} {
		schema.Tables = append(schema.Tables, m.NewTable(name))
	}
	opts := options()
	opts.ReservedFunctions = []string{"createUserProfilesTable"}
	opts.Patterns.Table = "[datetime]_[name].go"
	g := mustGenerate(t, opts, schema)
	var functions []string
	for _, file := range g.Files {
		functions = append(functions, file.Function)
	}
	if want := "userProfiles,userProfiles2,userProfiles3"; strings.Join(functions, ",") != want {
		t.Errorf("functions %v, want %s", functions, want)
	}

	schema = &m.Schema{Driver: m.SQLite, Tables: []m.Table{m.NewTable("select"), m.NewTable("x_test")}}
	opts = options()
	opts.Patterns.Table = "[name].go"
	g = mustGenerate(t, opts, schema)
	if g.Files[0].Function != "migrateSelect" || g.Files[1].Filename != "x_test_migration.go" {
		t.Errorf("%s in %s", g.Files[0].Function, g.Files[1].Filename)
	}
}

func TestAnAutoIncrementColumnThatIsNotTheWholePrimaryKeyIsReported(t *testing.T) {
	table := m.NewTable("pairs")
	a := m.NewColumn("a", m.Integer(m.SizeRegular))
	a.AutoIncrement = true
	table.Columns = []m.Column{a, m.NewColumn("b", m.Integer(m.SizeRegular))}
	table.Indexes = []m.Index{m.NewIndex("", m.IndexPrimary, "a", "b")}
	g := mustGenerate(t, options(), &m.Schema{Driver: m.Postgres, Tables: []m.Table{table}})
	if !hasNote(notesOf(g), "isn't the whole primary key") {
		t.Errorf("notes %q", notesOf(g))
	}
	if out := contents(t, g, "_create_pairs_table.go"); strings.Contains(out, "Primary(") {
		t.Errorf("a second primary key:\n%s", out)
	}
}

func TestIntegerColumnsFollowTheDatabase(t *testing.T) {
	table := m.NewTable("counters")
	column := func(name string, size m.Size, unsigned, auto bool) m.Column {
		c := m.NewColumn(name, m.Integer(size))
		c.Unsigned, c.AutoIncrement = unsigned, auto
		return c
	}
	table.Columns = []m.Column{
		column("id", m.SizeRegular, false, true),
		column("small", m.SizeSmall, true, false),
		column("tiny", m.SizeTiny, false, false),
	}
	out, err := m.NewGenerator(options()).TableMigration(m.MySQL, &table)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, out, `table.Integer("id").AutoIncrement()`, `table.SmallInteger("small").Unsigned()`, `table.TinyInteger("tiny")`)

	out, err = m.NewGenerator(options()).TableMigration(m.Postgres, &table)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, out, `table.Increments("id")`, `table.SmallInteger("small")`)
	if strings.Contains(out, "Unsigned") {
		t.Errorf("PostgreSQL has no unsigned integers:\n%s", out)
	}

	out, err = m.NewGenerator(options()).TableMigration(m.SQLite, &table)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, out, `table.ID()`)
}
