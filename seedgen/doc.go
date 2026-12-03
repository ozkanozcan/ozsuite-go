// Package seedgen writes Laravel Go seeders from rows that are already in a
// database. It is the Go counterpart of orangehill/iseed (inverse seed
// generator): a seeder deletes the table's rows and inserts the given ones in
// chunks.
//
// It is a community package, not an official Laravel package. The package is
// framework-free: it turns a [Table] (column names and Go values) into Go
// source, and edits the text of a seeders.go file. The generated code uses
// go.laravel.com, but this package does not import it. The laravelgo/seedgen
// module adds the iseed console command that reads the rows from a database.
//
//	table := seedgen.Table{
//		Name:    "users",
//		Columns: []string{"id", "name"},
//		Rows:    [][]any{{int64(1), "Ada"}},
//	}
//	seeder, err := seedgen.Generate(table, seedgen.Options{})
//	// seeder.File == "users_table_seeder.go", seeder.Source is gofmt'd Go.
//
// Values keep their type, so the seeder behaves the same on every database:
// nil is NULL, booleans, integers and floats are literals, strings are quoted
// (invisible and bidirectional Unicode marks are escaped), []byte is binary
// data, and time.Time is a time.Date call. Types that implement
// database/sql/driver.Valuer are written as the value they return.
package seedgen
