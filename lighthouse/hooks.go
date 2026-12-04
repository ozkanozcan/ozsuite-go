package lighthouse

import "context"

// Authenticator finds the signed-in user of a request. The host application provides it; the
// adapter for a web framework reads the user from its session or token guard.
type Authenticator interface {
	// Authenticate returns the user for the request in ctx, or nil for a guest. guards names the
	// guards a directive asks for, such as @guard(with: ["api"]); it is empty for the default guard.
	Authenticate(ctx context.Context, guards []string) (any, error)
}

// AuthenticatorFunc adapts a function to Authenticator.
type AuthenticatorFunc func(ctx context.Context, guards []string) (any, error)

// Authenticate calls f.
func (f AuthenticatorFunc) Authenticate(ctx context.Context, guards []string) (any, error) {
	return f(ctx, guards)
}

// GateCheck is what a Gate receives for an ability check.
type GateCheck struct {
	// Ability is the ability, such as "update".
	Ability string
	// Model is the model type the check is about, such as "Post"; empty for plain gates.
	Model string
	// Subject is the model instance, when the check is about one.
	Subject any
	// Args are the extra arguments of the directive.
	Args []any
	// User is the signed-in user, nil for a guest.
	User any
}

// Gate checks abilities for the authorization directives.
type Gate interface {
	Check(ctx context.Context, check GateCheck) (bool, error)
}

// GateFunc adapts a function to Gate.
type GateFunc func(ctx context.Context, check GateCheck) (bool, error)

// Check calls f.
func (f GateFunc) Check(ctx context.Context, check GateCheck) (bool, error) { return f(ctx, check) }

// Abilities is a Gate made of one function per ability name, such as policies registered by
// ability. An ability without a function is denied.
type Abilities map[string]func(ctx context.Context, check GateCheck) (bool, error)

// Check runs the function of the ability.
func (a Abilities) Check(ctx context.Context, check GateCheck) (bool, error) {
	fn, ok := a[check.Ability]
	if !ok {
		return false, nil
	}
	return fn(ctx, check)
}

// Hasher hashes values for @hash. There is no default, because a safe password hash is not part of
// the standard library; the adapter plugs in the framework's hasher.
type Hasher interface {
	Hash(ctx context.Context, value string) (string, error)
}

// HasherFunc adapts a function to Hasher.
type HasherFunc func(ctx context.Context, value string) (string, error)

// Hash calls f.
func (f HasherFunc) Hash(ctx context.Context, value string) (string, error) { return f(ctx, value) }

// ValueKind is what kind of value a rule applies to, which decides what min, max, between and size
// measure.
type ValueKind int

// The value kinds of FieldRules.
const (
	// KindOther is anything else.
	KindOther ValueKind = iota
	// KindString measures text length.
	KindString
	// KindNumber measures the numeric value.
	KindNumber
	// KindList measures the number of items.
	KindList
)

// RuleSpec is one parsed Laravel rule, such as max:255.
type RuleSpec struct {
	// Name is the rule name, such as "max".
	Name string
	// Params are the parameters, split on commas (regex keeps its whole pattern).
	Params []string
}

// FieldRules are the rules of one argument or input field, at a concrete path such as "input.email"
// or "items.0.name".
type FieldRules struct {
	// Path is the dotted path in the field's arguments.
	Path string
	// Rules are the rules, in order.
	Rules []RuleSpec
	// Attribute is a custom attribute name for messages; empty for the path.
	Attribute string
	// Messages are custom messages by rule name.
	Messages map[string]string
	// Kind is what the value is.
	Kind ValueKind
}

// Validator validates arguments against @rules. Validate returns the failure messages keyed by path,
// or an empty map when the input is valid. The core ships DefaultValidator; the adapter can plug in
// the framework's validation so messages match the rest of the application.
type Validator interface {
	Validate(ctx context.Context, input map[string]any, rules []FieldRules) (map[string][]string, error)
}

// ValidatorFunc adapts a function to Validator.
type ValidatorFunc func(ctx context.Context, input map[string]any, rules []FieldRules) (map[string][]string, error)

// Validate calls f.
func (f ValidatorFunc) Validate(ctx context.Context, input map[string]any, rules []FieldRules) (map[string][]string, error) {
	return f(ctx, input, rules)
}
