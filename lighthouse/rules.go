package lighthouse

import (
	"fmt"
	"sort"
	"strings"
)

// ruleSet is one @rules directive: the rules, a custom attribute and custom messages.
type ruleSet struct {
	rules     []RuleSpec
	attribute string
	messages  map[string]string
}

// ParseRule parses a Laravel rule string such as "max:255" or "in:a,b". Parameters are split on
// commas, except for regex and not_regex, which keep their whole pattern.
func ParseRule(rule string) (RuleSpec, error) {
	name, params, hasParams := strings.Cut(rule, ":")
	name = strings.TrimSpace(name)
	spec := RuleSpec{Name: name}
	if hasParams {
		if name == "regex" || name == "not_regex" {
			spec.Params = []string{params}
		} else {
			for _, param := range strings.Split(params, ",") {
				spec.Params = append(spec.Params, strings.TrimSpace(param))
			}
		}
	}
	arity, known := ruleArity[name]
	if !known {
		return spec, fmt.Errorf("the validation rule [%s] is not supported", name)
	}
	if len(spec.Params) < arity {
		return spec, fmt.Errorf("the validation rule [%s] needs %d parameter(s)", name, arity)
	}
	return spec, nil
}

// ruleArity lists the rules the built-in validator implements with their minimum number of
// parameters.
var ruleArity = map[string]int{
	"required": 0, "nullable": 0, "sometimes": 0, "bail": 0, "string": 0, "integer": 0, "numeric": 0,
	"boolean": 0, "array": 0, "email": 0, "url": 0, "uuid": 0, "date": 0, "confirmed": 0, "filled": 0,
	"present": 0, "accepted": 0, "alpha": 0, "alpha_num": 0, "alpha_dash": 0, "lowercase": 0, "uppercase": 0,
	"min": 1, "max": 1, "size": 1, "in": 1, "not_in": 1, "regex": 1, "not_regex": 1, "same": 1,
	"different": 1, "required_with": 1, "required_without": 1, "required_with_all": 1,
	"required_without_all": 1, "prohibits": 1, "starts_with": 1, "ends_with": 1, "gt": 1, "gte": 1,
	"lt": 1, "lte": 1, "unique": 1, "exists": 1, "digits": 1,
	"between": 2, "required_if": 2, "required_unless": 2, "digits_between": 2,
}

// parseRuleSet reads a @rules directive.
func parseRuleSet(apply []string, attribute string, messages any) (ruleSet, error) {
	set := ruleSet{attribute: attribute, messages: map[string]string{}}
	for _, rule := range apply {
		spec, err := ParseRule(rule)
		if err != nil {
			return set, err
		}
		set.rules = append(set.rules, spec)
	}
	switch m := messages.(type) {
	case []any:
		for _, item := range m {
			entry, _ := item.(map[string]any)
			rule, _ := entry["rule"].(string)
			message, _ := entry["message"].(string)
			if rule != "" {
				set.messages[rule] = message
			}
		}
	case map[string]any:
		for rule, message := range m {
			if text, ok := message.(string); ok {
				set.messages[rule] = text
			}
		}
	}
	return set, nil
}

// referenceRules name other fields in their parameters; Lighthouse qualifies those references with
// the path of the input they are in.
var referenceRules = map[string]bool{
	"same": true, "different": true, "required_with": true, "required_without": true,
	"required_with_all": true, "required_without_all": true, "prohibits": true, "gt": true, "gte": true,
	"lt": true, "lte": true, "required_if": true, "required_unless": true,
}

func qualifyRule(spec RuleSpec, prefix string) RuleSpec {
	if prefix == "" || !referenceRules[spec.Name] || len(spec.Params) == 0 {
		return spec
	}
	params := append([]string(nil), spec.Params...)
	switch spec.Name {
	case "required_if", "required_unless":
		params[0] = prefix + "." + params[0]
	case "gt", "gte", "lt", "lte":
		if _, isNumber := toFloat64(params[0]); !isNumber {
			params[0] = prefix + "." + params[0]
		}
	default:
		for i := range params {
			params[i] = prefix + "." + params[i]
		}
	}
	return RuleSpec{Name: spec.Name, Params: params}
}

// collectRules gathers the @rules of the given arguments at concrete paths. Rules on a list
// argument apply to each item, like Lighthouse.
func collectRules(plans []*valuePlan, values Row, prefix string, out *[]FieldRules) error {
	for _, vp := range plans {
		path := vp.name
		if prefix != "" {
			path = prefix + "." + vp.name
		}
		value := values[vp.name]

		for _, bd := range vp.directives {
			if bd.spec.rules == nil {
				continue
			}
			set, err := bd.spec.rules(bd.d)
			if err != nil {
				continue // checked when the schema was built
			}
			rules := make([]RuleSpec, len(set.rules))
			for i, spec := range set.rules {
				rules[i] = qualifyRule(spec, prefix)
			}
			if vp.typ.Elem != nil && !bd.spec.arrayRules {
				items, _ := value.([]any)
				for i := range items {
					*out = append(*out, FieldRules{
						Path: fmt.Sprintf("%s.%d", path, i), Rules: rules, Attribute: set.attribute,
						Messages: set.messages, Kind: valueKind(vp.typ.Elem.Name(), false, rules),
					})
				}
				continue
			}
			*out = append(*out, FieldRules{
				Path: path, Rules: rules, Attribute: set.attribute, Messages: set.messages,
				Kind: valueKind(vp.typ.Name(), bd.spec.arrayRules && vp.typ.Elem != nil, rules),
			})
		}

		if vp.validator != nil {
			if row, ok := value.(Row); ok {
				found, err := validatorRules(vp.validator, row, path)
				if err != nil {
					return err
				}
				*out = append(*out, found...)
			}
		}
		if vp.input == nil {
			continue
		}
		inputAt := func(row Row, at string) error {
			if vp.input.validator != nil {
				found, err := validatorRules(vp.input.validator, row, at)
				if err != nil {
					return err
				}
				*out = append(*out, found...)
			}
			return collectRules(vp.input.fields, row, at, out)
		}
		switch v := value.(type) {
		case Row:
			if err := inputAt(v, path); err != nil {
				return err
			}
		case []any:
			for i, item := range v {
				if row, ok := item.(Row); ok {
					if err := inputAt(row, fmt.Sprintf("%s.%d", path, i)); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// validatorRules computes the rules of a @validator for the values of the object at prefix.
func validatorRules(v *ValidatorClass, values Row, prefix string) ([]FieldRules, error) {
	computed := v.Rules(values)
	paths := make([]string, 0, len(computed))
	for path := range computed {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var out []FieldRules
	for _, path := range paths {
		var rules []RuleSpec
		messages := map[string]string{}
		for _, text := range computed[path] {
			spec, err := ParseRule(text)
			if err != nil {
				return nil, fmt.Errorf("lighthouse: @validator rules for [%s]: %w", path, err)
			}
			rules = append(rules, qualifyRule(spec, prefix))
			if message, ok := v.Messages[path+"."+spec.Name]; ok {
				messages[spec.Name] = message
			}
		}
		full := path
		if prefix != "" {
			full = prefix + "." + path
		}
		kind := valueKind("", false, rules)
		if kind == KindOther {
			value, _ := lookupPath(values, path)
			switch value.(type) {
			case string:
				kind = KindString
			case int64, float64:
				kind = KindNumber
			case []any:
				kind = KindList
			}
		}
		out = append(out, FieldRules{Path: full, Rules: rules, Attribute: v.Attributes[path], Messages: messages, Kind: kind})
	}
	return out, nil
}

// applyValidated runs the hooks that transform values after validation (@hash), following nested
// inputs.
func applyValidated(c *fieldCall, plans []*valuePlan, values Row) error {
	for _, vp := range plans {
		value, ok := values[vp.name]
		if !ok || value == nil {
			continue
		}
		for _, bd := range vp.directives {
			if bd.spec.validated == nil {
				continue
			}
			transformed, err := bd.spec.validated(c, value, bd.d)
			if err != nil {
				return err
			}
			value = transformed
			values[vp.name] = value
		}
		if vp.input == nil {
			continue
		}
		switch v := value.(type) {
		case Row:
			if err := applyValidated(c, vp.input.fields, v); err != nil {
				return err
			}
		case []any:
			for _, item := range v {
				if row, ok := item.(Row); ok {
					if err := applyValidated(c, vp.input.fields, row); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// valueKind decides what min, max, between and size measure for a value of the named type.
func valueKind(typeName string, list bool, rules []RuleSpec) ValueKind {
	if list {
		return KindList
	}
	for _, rule := range rules {
		switch rule.Name {
		case "integer", "numeric":
			return KindNumber
		case "array":
			return KindList
		}
	}
	switch typeName {
	case "Int", "Float":
		return KindNumber
	case "String", "ID":
		return KindString
	}
	return KindOther
}
