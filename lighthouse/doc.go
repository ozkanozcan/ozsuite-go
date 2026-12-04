// Package lighthouse is an SDL-first GraphQL server: write a schema, annotate fields with
// Lighthouse directives such as @all, @paginate, @create or @belongsTo, and the server resolves
// them against a database. It is the Laravel Go counterpart of nuwave/lighthouse and keeps its
// directive names, arguments, generated types, conventions and error format, so a Lighthouse
// schema usually works unchanged.
//
// The package is framework-free. Queries go through a DataSource; SQLSource implements it on
// database/sql for SQLite, PostgreSQL and MySQL. Authentication, authorization, validation and
// hashing are hooks (Authenticator, Gate, Validator, Hasher) that a host or a framework adapter
// provides; DefaultValidator implements the common Laravel rules for @rules.
//
//	server, err := lighthouse.New(lighthouse.Config{
//		SchemaPath: "graphql/schema.graphql",
//		DataSource: lighthouse.NewSQLSource(db, lighthouse.SQLOptions{Dialect: lighthouse.Postgres}),
//	}).
//		Resolver("Hello", func(p lighthouse.ResolveParams) (any, error) {
//			return "Hello, " + p.Args["name"].(string) + "!", nil
//		}).
//		Build()
//	if err != nil {
//		log.Fatal(err)
//	}
//	http.Handle("/graphql", server)
//
// Execution is batched and breadth-first: a field is resolved for every parent of a level at
// once, so relation directives load the children of all parents with one query per level.
//
// It is a community package, not an official Laravel package.
package lighthouse
