// Package migrationgen generates Laravel Go migrations from an existing
// database: the Go counterpart of kitloong/laravel-migrations-generator.
//
// It is a community package, not an official Laravel package. The package
// does not depend on any framework or database driver:
//
//   - Introspect reads a SQLite, MySQL, MariaDB or PostgreSQL catalog into a
//     Schema through the Database interface (one method that runs a query and
//     returns text rows).
//   - Generator turns a Schema into migration files in Laravel Go's format:
//     one Go function per migration that calls the schema builder, plus an
//     entry in the All list of migrations.go.
//   - WriteFiles writes the files and updates migrations.go.
//
// The Laravel Go adapter, github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen,
// implements Database for a framework connection and adds the migrate:generate
// command.
//
//	schema, err := migrationgen.Introspect(ctx, database, migrationgen.DefaultIntrospectOptions())
//	generator := migrationgen.NewGenerator(migrationgen.NowOptions())
//	generation, err := generator.GenerateIn(schema, "database/migrations")
//	written, err := migrationgen.WriteFiles("database/migrations", generation)
package migrationgen
