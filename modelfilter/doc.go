// Package modelfilter maps the keys of a request's query string to filter
// methods that narrow a query. It is the Go counterpart of the PHP package
// tucker-eric/eloquentfilter, written from the package's public behavior and
// documentation.
//
// It is a community package, not an official Laravel package. This module is
// framework-free: a [Filter] works on any query type Q, so it runs without a
// database. The laravelgo/modelfilter module adds the model filters for
// Laravel Go, relation filters, pagination that keeps the filters and the
// model:filter command.
//
// A filter registers one method per input key. company_id calls the method
// "company" (a trailing _id is dropped) and first_name calls "firstName"
// (camel case), like the PHP package:
//
//	filter := modelfilter.New[[]string]().
//		Method("company", func(q []string, value any) []string {
//			return append(q, fmt.Sprintf("company_id = %v", value))
//		})
//
//	input := modelfilter.NewInput().Set("company_id", 7).Set("name", "")
//	applied := filter.Handle(nil, input)
//	// applied.Query == []string{"company_id = 7"}
//
// Empty input ("", nil, empty lists) never reaches a method and is not part of
// [Applied.Input].
package modelfilter
