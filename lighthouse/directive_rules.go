package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @rules validates an argument or input field with Laravel rule strings through the Validator.
func init() {
	register(&directive{
		name: "rules",
		sdl: `"Validate an argument using Laravel validation rules."
directive @rules(apply: [String!]!, attribute: String, messages: [_LighthouseRulesMessage!]) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION

"A custom message for a rule of @rules."
input _LighthouseRulesMessage {
  rule: String!
  message: String!
}`,
		rules: func(d *ast.Directive) (ruleSet, error) {
			apply, _ := dirStrings(d, "apply")
			return parseRuleSet(apply, dirStringOr(d, "attribute", ""), dirArg(d, "messages"))
		},
	})
}
