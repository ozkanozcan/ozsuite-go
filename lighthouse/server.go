package lighthouse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/parser"
	"github.com/vektah/gqlparser/v2/validator"
)

// Server executes GraphQL requests against a built schema. It is safe for concurrent use.
type Server struct {
	cfg    Config
	info   *schemaInfo
	schema *ast.Schema

	resolvers     map[string]ResolverFunc
	batches       map[string]BatchResolverFunc
	methods       map[string]MethodFunc
	scopes        map[string]ScopeFunc
	builders      map[string]BuilderFunc
	scalars       map[string]Scalar
	models        map[string]modelInfo
	typeResolvers map[string]TypeResolverFunc
	softDeletes   map[string]string
	morphMap      map[string]string
	globalScopes  map[string][]namedScope
	builderFns    map[string]ScopeFunc
	complexities  map[string]ComplexityFunc
	validators    map[string]ValidatorClass
	rateLimiters  map[string]RateLimiterFunc
	limiter       *rateLimiter

	plans  map[string]*fieldPlan
	inputs map[string]*inputPlan
}

// Request is a GraphQL request.
type Request struct {
	Query         string         `json:"query"`
	OperationName string         `json:"operationName,omitempty"`
	Variables     map[string]any `json:"variables,omitempty"`
	Extensions    map[string]any `json:"extensions,omitempty"`
}

// Response is a GraphQL response. Data is absent when the request failed before execution and
// null when a non-null field failed at the root.
type Response struct {
	Data       json.RawMessage `json:"data,omitempty"`
	Errors     []*Error        `json:"errors,omitempty"`
	Extensions map[string]any  `json:"extensions,omitempty"`
}

// Schema returns the validated schema, with the types and arguments the directives generated.
func (s *Server) Schema() *ast.Schema { return s.schema }

// Execute runs a request. ctx carries the DataSource (WithDataSource, else Config.DataSource),
// the user (WithUser, else the Authenticator) and cancellation.
func (s *Server) Execute(ctx context.Context, req Request) *Response {
	return s.execute(ctx, req, false)
}

func (s *Server) execute(ctx context.Context, req Request, internal bool) *Response {
	doc, parseErr := parser.ParseQuery(&ast.Source{Name: "query", Input: req.Query})
	if parseErr != nil {
		return &Response{Errors: gqlErrors(parseErr)}
	}
	if list := validator.Validate(s.schema, doc); len(list) > 0 {
		return &Response{Errors: gqlErrorList(list)}
	}

	op, err := selectOperation(doc, req.OperationName)
	if err != nil {
		return &Response{Errors: []*Error{{Message: err.Error()}}}
	}
	if !internal {
		if errs := s.analyze(doc, op, req.Variables); len(errs) > 0 {
			return &Response{Errors: errs}
		}
	}

	vars, varErr := validator.VariableValues(s.schema, op, req.Variables)
	if varErr != nil {
		return &Response{Errors: gqlErrors(varErr)}
	}

	var root *ast.Definition
	switch op.Operation {
	case ast.Mutation:
		root = s.schema.Mutation
	case ast.Subscription:
		return &Response{Errors: []*Error{{Message: "Subscriptions are not supported."}}}
	default:
		root = s.schema.Query
	}
	if root == nil {
		return &Response{Errors: []*Error{{Message: fmt.Sprintf("Schema is not configured for %ss.", op.Operation)}}}
	}

	if DataSourceFrom(ctx) == nil && s.cfg.DataSource != nil {
		ctx = WithDataSource(ctx, s.cfg.DataSource)
	}
	ctx = context.WithValue(ctx, requestStateKey, &requestState{auth: s.cfg.Authenticator})

	e := &execution{s: s, ctx: ctx, doc: doc, op: op, vars: vars}
	e.run(root)

	resp := &Response{Errors: e.errs}
	if e.dataNull {
		resp.Data = json.RawMessage("null")
		return resp
	}
	data, marshalErr := json.Marshal(e.data)
	if marshalErr != nil {
		resp.Data = json.RawMessage("null")
		resp.Errors = append(resp.Errors, toGraphQLError(marshalErr, nil, nil, s.cfg.Debug))
		return resp
	}
	resp.Data = data
	return resp
}

func selectOperation(doc *ast.QueryDocument, name string) (*ast.OperationDefinition, error) {
	if name != "" {
		if op := doc.Operations.ForName(name); op != nil {
			return op, nil
		}
		return nil, fmt.Errorf("Unknown operation named \"%s\".", name)
	}
	switch len(doc.Operations) {
	case 0:
		return nil, errors.New("Must provide an operation.")
	case 1:
		return doc.Operations[0], nil
	}
	return nil, errors.New("Must provide operation name if query contains multiple operations.")
}

func gqlErrors(err error) []*Error {
	var list gqlerror.List
	if errors.As(err, &list) {
		return gqlErrorList(list)
	}
	var single *gqlerror.Error
	if errors.As(err, &single) {
		return gqlErrorList(gqlerror.List{single})
	}
	return []*Error{{Message: err.Error()}}
}

func gqlErrorList(list gqlerror.List) []*Error {
	out := make([]*Error, 0, len(list))
	for _, item := range list {
		e := &Error{Message: item.Message}
		if len(item.Path) == 2 && item.Path[0] == ast.PathName("variable") {
			if name, ok := item.Path[1].(ast.PathName); ok {
				out = append(out, &Error{Message: fmt.Sprintf("Variable \"$%s\" %s", name, item.Message)})
				continue
			}
		}
		for _, loc := range item.Locations {
			e.Locations = append(e.Locations, Location{Line: loc.Line, Column: loc.Column})
		}
		if len(item.Path) > 0 {
			for _, segment := range item.Path {
				switch v := segment.(type) {
				case ast.PathName:
					e.Path = append(e.Path, string(v))
				case ast.PathIndex:
					e.Path = append(e.Path, int(v))
				}
			}
		}
		out = append(out, e)
	}
	return out
}
