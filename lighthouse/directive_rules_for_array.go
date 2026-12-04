package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @rulesForArray validates a list value itself (such as min:2 items), where @rules validates each
// item.
func init() {
	register(&directive{
		name: "rulesForArray",
		sdl: `"Run validation on an array itself, using Laravel built-in validation."
directive @rulesForArray(apply: [String!]!, attribute: String, messages: [_LighthouseRulesMessage!]) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
		arrayRules: true,
		rules: func(d *ast.Directive) (ruleSet, error) {
			apply, _ := dirStrings(d, "apply")
			return parseRuleSet(apply, dirStringOr(d, "attribute", ""), dirArg(d, "messages"))
		},
	})
}
