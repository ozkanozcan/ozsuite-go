package lighthouse

import (
	"context"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// DefaultValidator implements the common Laravel validation rules with Laravel's English messages,
// so @rules works without a framework. unique and exists query the request's DataSource.
//
// Supported rules: accepted, alpha, alpha_dash, alpha_num, array, bail, between, boolean,
// confirmed, date, different, digits, digits_between, email, ends_with, exists, filled, gt, gte,
// in, integer, lowercase, lt, lte, max, min, not_in, not_regex, nullable, numeric, present,
// prohibits, regex, required, required_if, required_unless, required_with, required_with_all,
// required_without, required_without_all, same, size, sometimes, starts_with, string, unique,
// uppercase, url, uuid.
type DefaultValidator struct{}

// implicitRules run even when the value is empty.
var implicitRules = map[string]bool{
	"required": true, "required_with": true, "required_with_all": true, "required_without": true,
	"required_without_all": true, "required_if": true, "required_unless": true, "filled": true,
	"present": true, "accepted": true,
}

// Validate checks the input against the rules and returns the failure messages by path.
func (DefaultValidator) Validate(ctx context.Context, input map[string]any, rules []FieldRules) (map[string][]string, error) {
	messages := map[string][]string{}
	for _, field := range rules {
		value, present := lookupPath(input, field.Path)
		if hasRule(field.Rules, "sometimes") && !present {
			continue
		}
		if hasRule(field.Rules, "nullable") && value == nil {
			continue
		}
		bail := hasRule(field.Rules, "bail")
		for _, rule := range field.Rules {
			switch rule.Name {
			case "nullable", "sometimes", "bail":
				continue
			}
			if !implicitRules[rule.Name] && isEmptyValue(value) {
				continue
			}
			ok, err := checkRule(ctx, input, field, rule, value, present)
			if err != nil {
				return nil, err
			}
			if ok {
				continue
			}
			messages[field.Path] = append(messages[field.Path], ruleMessage(field, rule, value))
			if bail {
				break
			}
		}
	}
	return messages, nil
}

func hasRule(rules []RuleSpec, name string) bool {
	for _, rule := range rules {
		if rule.Name == name {
			return true
		}
	}
	return false
}

// lookupPath reads a dotted path such as "input.items.0.name".
func lookupPath(input map[string]any, path string) (any, bool) {
	var current any = input
	for _, segment := range strings.Split(path, ".") {
		switch c := current.(type) {
		case map[string]any:
			value, ok := c[segment]
			if !ok {
				return nil, false
			}
			current = value
		case []any:
			i, err := strconv.Atoi(segment)
			if err != nil || i < 0 || i >= len(c) {
				return nil, false
			}
			current = c[i]
		default:
			return nil, false
		}
	}
	return current, true
}

func filled(input map[string]any, path string) bool {
	value, _ := lookupPath(input, path)
	return !isEmptyValue(value)
}

// size measures a value for min, max, between, size, gt, gte, lt and lte.
func size(value any, kind ValueKind) (float64, bool) {
	switch kind {
	case KindNumber:
		return toFloat64(value)
	case KindList:
		switch v := value.(type) {
		case []any:
			return float64(len(v)), true
		case map[string]any:
			return float64(len(v)), true
		}
		return 0, false
	}
	if items, ok := value.([]any); ok {
		return float64(len(items)), true
	}
	text, ok := toString(value)
	if !ok {
		return 0, false
	}
	return float64(utf8.RuneCountInString(text)), true
}

func param(rule RuleSpec, i int) string {
	if i < len(rule.Params) {
		return rule.Params[i]
	}
	return ""
}

func number(text string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return f
}

var (
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	dateLayouts = []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02", "2006-01-02 15:04"}
)

// compilePattern turns a PHP regex such as /^a+$/i into a Go regular expression.
func compilePattern(pattern string) (*regexp.Regexp, error) {
	if len(pattern) >= 2 {
		delimiter := pattern[0]
		if !unicode.IsLetter(rune(delimiter)) && !unicode.IsDigit(rune(delimiter)) && delimiter != '\\' {
			if end := strings.LastIndexByte(pattern, delimiter); end > 0 {
				body, flags := pattern[1:end], pattern[end+1:]
				flags = strings.Map(func(r rune) rune {
					if strings.ContainsRune("imsU", r) {
						return r
					}
					return -1
				}, flags)
				if flags != "" {
					body = "(?" + flags + ")" + body
				}
				return regexp.Compile(body)
			}
		}
	}
	return regexp.Compile(pattern)
}

func stringsOf(value any) []string {
	if items, ok := value.([]any); ok {
		out := make([]string, 0, len(items))
		for _, item := range items {
			if s, ok := toString(item); ok {
				out = append(out, s)
			}
		}
		return out
	}
	if s, ok := toString(value); ok {
		return []string{s}
	}
	return nil
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func checkRule(ctx context.Context, input map[string]any, field FieldRules, rule RuleSpec, value any, present bool) (bool, error) {
	text, isText := value.(string)
	switch rule.Name {
	case "required":
		return !isEmptyValue(value), nil
	case "filled":
		return !present || !isEmptyValue(value), nil
	case "present":
		return present, nil
	case "accepted":
		s, _ := toString(value)
		return contains([]string{"yes", "on", "1", "true"}, strings.ToLower(s)), nil
	case "required_with":
		for _, other := range rule.Params {
			if filled(input, other) {
				return !isEmptyValue(value), nil
			}
		}
		return true, nil
	case "required_with_all":
		for _, other := range rule.Params {
			if !filled(input, other) {
				return true, nil
			}
		}
		return !isEmptyValue(value), nil
	case "required_without":
		for _, other := range rule.Params {
			if !filled(input, other) {
				return !isEmptyValue(value), nil
			}
		}
		return true, nil
	case "required_without_all":
		for _, other := range rule.Params {
			if filled(input, other) {
				return true, nil
			}
		}
		return !isEmptyValue(value), nil
	case "required_if", "required_unless":
		other, _ := lookupPath(input, param(rule, 0))
		otherText, _ := toString(other)
		matches := contains(rule.Params[1:], otherText)
		if (rule.Name == "required_if") == matches {
			return !isEmptyValue(value), nil
		}
		return true, nil
	case "prohibits":
		for _, other := range rule.Params {
			if filled(input, other) {
				return false, nil
			}
		}
		return true, nil
	case "string":
		return isText, nil
	case "integer":
		if _, isBool := value.(bool); isBool {
			return false, nil
		}
		_, ok := toInt64(value)
		return ok, nil
	case "numeric":
		if _, isBool := value.(bool); isBool {
			return false, nil
		}
		_, ok := toFloat64(value)
		return ok, nil
	case "boolean":
		switch v := value.(type) {
		case bool:
			return true, nil
		case string:
			return contains([]string{"0", "1", "true", "false"}, v), nil
		}
		i, ok := toInt64(value)
		return ok && (i == 0 || i == 1), nil
	case "array":
		switch value.(type) {
		case []any, map[string]any:
			return true, nil
		}
		return false, nil
	case "email":
		if !isText {
			return false, nil
		}
		addr, err := mail.ParseAddress(text)
		return err == nil && addr.Address == text && strings.Contains(text, "."), nil
	case "url":
		if !isText {
			return false, nil
		}
		u, err := url.Parse(text)
		return err == nil && u.Scheme != "" && u.Host != "", nil
	case "uuid":
		return isText && uuidPattern.MatchString(text), nil
	case "date":
		if _, isTime := value.(time.Time); isTime {
			return true, nil
		}
		if !isText {
			return false, nil
		}
		for _, layout := range dateLayouts {
			if _, err := time.Parse(layout, text); err == nil {
				return true, nil
			}
		}
		return false, nil
	case "alpha", "alpha_num", "alpha_dash":
		if !isText {
			return false, nil
		}
		for _, r := range text {
			ok := unicode.IsLetter(r) || unicode.IsMark(r) ||
				(rule.Name != "alpha" && unicode.IsDigit(r)) ||
				(rule.Name == "alpha_dash" && (r == '-' || r == '_'))
			if !ok {
				return false, nil
			}
		}
		return true, nil
	case "lowercase":
		return isText && strings.ToLower(text) == text, nil
	case "uppercase":
		return isText && strings.ToUpper(text) == text, nil
	case "starts_with", "ends_with":
		s, _ := toString(value)
		for _, affix := range rule.Params {
			if (rule.Name == "starts_with" && strings.HasPrefix(s, affix)) || (rule.Name == "ends_with" && strings.HasSuffix(s, affix)) {
				return true, nil
			}
		}
		return false, nil
	case "digits", "digits_between":
		s, _ := toString(value)
		for _, r := range s {
			if r < '0' || r > '9' {
				return false, nil
			}
		}
		n := float64(len(s))
		if rule.Name == "digits" {
			return n == number(param(rule, 0)), nil
		}
		return n >= number(param(rule, 0)) && n <= number(param(rule, 1)), nil
	case "min", "max", "size", "between":
		measured, ok := size(value, field.Kind)
		if !ok {
			return false, nil
		}
		switch rule.Name {
		case "min":
			return measured >= number(param(rule, 0)), nil
		case "max":
			return measured <= number(param(rule, 0)), nil
		case "size":
			return measured == number(param(rule, 0)), nil
		}
		return measured >= number(param(rule, 0)) && measured <= number(param(rule, 1)), nil
	case "gt", "gte", "lt", "lte":
		measured, ok := size(value, field.Kind)
		if !ok {
			return false, nil
		}
		limit, isNumber := strconv.ParseFloat(param(rule, 0), 64)
		if isNumber != nil {
			other, found := lookupPath(input, param(rule, 0))
			if !found {
				return false, nil
			}
			if limit, ok = size(other, field.Kind); !ok {
				return false, nil
			}
		}
		switch rule.Name {
		case "gt":
			return measured > limit, nil
		case "gte":
			return measured >= limit, nil
		case "lt":
			return measured < limit, nil
		}
		return measured <= limit, nil
	case "in", "not_in":
		values := stringsOf(value)
		for _, v := range values {
			if contains(rule.Params, v) != (rule.Name == "in") {
				return false, nil
			}
		}
		return len(values) > 0, nil
	case "regex", "not_regex":
		re, err := compilePattern(param(rule, 0))
		if err != nil {
			return false, fmt.Errorf("lighthouse: invalid regex rule %q: %w", param(rule, 0), err)
		}
		s, _ := toString(value)
		return re.MatchString(s) == (rule.Name == "regex"), nil
	case "confirmed":
		other, _ := lookupPath(input, field.Path+"_confirmation")
		return fmt.Sprint(other) == fmt.Sprint(value), nil
	case "same", "different":
		other, _ := lookupPath(input, param(rule, 0))
		equal := fmt.Sprint(other) == fmt.Sprint(value)
		return equal == (rule.Name == "same"), nil
	case "unique", "exists":
		return checkDatabaseRule(ctx, field, rule, value)
	}
	return false, fmt.Errorf("lighthouse: the validation rule [%s] is not supported", rule.Name)
}

// checkDatabaseRule implements unique:table,column,ignore,idColumn and exists:table,column.
func checkDatabaseRule(ctx context.Context, field FieldRules, rule RuleSpec, value any) (bool, error) {
	ds := DataSourceFrom(ctx)
	if ds == nil {
		return false, errNoDataSource
	}
	table := param(rule, 0)
	if model, _, ok := strings.Cut(table, ","); ok {
		table = model
	}
	column := param(rule, 1)
	if column == "" || column == "NULL" {
		column = lastSegment(field.Path)
	}
	q := Query{Table: table}
	if items, ok := value.([]any); ok {
		q.Conditions = append(q.Conditions, In{Column: column, Values: items})
	} else {
		q.Conditions = append(q.Conditions, Eq(column, value))
	}
	if rule.Name == "unique" {
		if ignore := param(rule, 2); ignore != "" && ignore != "NULL" {
			idColumn := param(rule, 3)
			if idColumn == "" {
				idColumn = "id"
			}
			q.Conditions = append(q.Conditions, Compare{Column: idColumn, Operator: OpNe, Value: ignore})
		}
	}
	result, err := ds.Aggregate(ctx, q, Aggregate{Function: AggCount, Column: "*"})
	if err != nil {
		return false, err
	}
	var count int64
	if len(result) > 0 {
		count, _ = toInt64(result[0].Value)
	}
	if rule.Name == "unique" {
		return count == 0, nil
	}
	if items, ok := value.([]any); ok {
		return count >= int64(len(items)), nil
	}
	return count > 0, nil
}

func lastSegment(path string) string {
	segments := strings.Split(path, ".")
	for i := len(segments) - 1; i >= 0; i-- {
		if _, err := strconv.Atoi(segments[i]); err != nil {
			return segments[i]
		}
	}
	return path
}

// displayName is how Laravel names an attribute in messages.
func displayName(path string) string {
	return strings.ReplaceAll(Snake(path), "_", " ")
}

// ruleMessage renders the message of a failed rule, honoring custom messages and attributes.
func ruleMessage(field FieldRules, rule RuleSpec, value any) string {
	attribute := field.Attribute
	if attribute == "" {
		attribute = displayName(field.Path)
	}
	message, custom := field.Messages[rule.Name]
	if !custom {
		message = defaultMessage(field, rule)
	}
	others := make([]string, len(rule.Params))
	for i, p := range rule.Params {
		others[i] = displayName(p)
	}
	replacer := strings.NewReplacer(
		":attribute", attribute,
		":other", displayName(param(rule, 0)),
		":values", strings.Join(valuesFor(rule, others), ", "),
		":value", param(rule, 0),
		":min", param(rule, 0),
		":max", maxParam(rule),
		":size", param(rule, 0),
		":digits", param(rule, 0),
	)
	return replacer.Replace(message)
}

func valuesFor(rule RuleSpec, others []string) []string {
	switch rule.Name {
	case "required_with", "required_with_all", "required_without", "required_without_all":
		return others
	case "required_if", "required_unless":
		if len(rule.Params) > 1 {
			return rule.Params[1:]
		}
		return nil
	}
	return rule.Params
}

func maxParam(rule RuleSpec) string {
	if rule.Name == "between" || rule.Name == "digits_between" {
		return param(rule, 1)
	}
	return param(rule, 0)
}

// defaultMessage returns Laravel's English message for a rule.
func defaultMessage(field FieldRules, rule RuleSpec) string {
	sized := func(numeric, text, list string) string {
		switch field.Kind {
		case KindNumber:
			return numeric
		case KindList:
			return list
		}
		return text
	}
	switch rule.Name {
	case "required":
		return "The :attribute field is required."
	case "filled":
		return "The :attribute field must have a value."
	case "present":
		return "The :attribute field must be present."
	case "accepted":
		return "The :attribute field must be accepted."
	case "required_with":
		return "The :attribute field is required when :values is present."
	case "required_with_all":
		return "The :attribute field is required when :values are present."
	case "required_without":
		return "The :attribute field is required when :values is not present."
	case "required_without_all":
		return "The :attribute field is required when none of :values are present."
	case "required_if":
		return "The :attribute field is required when :other is :values."
	case "required_unless":
		return "The :attribute field is required unless :other is in :values."
	case "prohibits":
		return "The :attribute field prohibits :values from being present."
	case "string":
		return "The :attribute field must be a string."
	case "integer":
		return "The :attribute field must be an integer."
	case "numeric":
		return "The :attribute field must be a number."
	case "boolean":
		return "The :attribute field must be true or false."
	case "array":
		return "The :attribute field must be an array."
	case "email":
		return "The :attribute field must be a valid email address."
	case "url":
		return "The :attribute field must be a valid URL."
	case "uuid":
		return "The :attribute field must be a valid UUID."
	case "date":
		return "The :attribute field must be a valid date."
	case "alpha":
		return "The :attribute field must only contain letters."
	case "alpha_num":
		return "The :attribute field must only contain letters and numbers."
	case "alpha_dash":
		return "The :attribute field must only contain letters, numbers, dashes, and underscores."
	case "lowercase":
		return "The :attribute field must be lowercase."
	case "uppercase":
		return "The :attribute field must be uppercase."
	case "starts_with":
		return "The :attribute field must start with one of the following: :values."
	case "ends_with":
		return "The :attribute field must end with one of the following: :values."
	case "digits":
		return "The :attribute field must be :digits digits."
	case "digits_between":
		return "The :attribute field must be between :min and :max digits."
	case "min":
		return sized("The :attribute field must be at least :min.", "The :attribute field must be at least :min characters.", "The :attribute field must have at least :min items.")
	case "max":
		return sized("The :attribute field must not be greater than :max.", "The :attribute field must not be greater than :max characters.", "The :attribute field must not have more than :max items.")
	case "size":
		return sized("The :attribute field must be :size.", "The :attribute field must be :size characters.", "The :attribute field must contain :size items.")
	case "between":
		return sized("The :attribute field must be between :min and :max.", "The :attribute field must be between :min and :max characters.", "The :attribute field must have between :min and :max items.")
	case "gt":
		return sized("The :attribute field must be greater than :value.", "The :attribute field must be greater than :value characters.", "The :attribute field must have more than :value items.")
	case "gte":
		return sized("The :attribute field must be greater than or equal to :value.", "The :attribute field must be greater than or equal to :value characters.", "The :attribute field must have :value items or more.")
	case "lt":
		return sized("The :attribute field must be less than :value.", "The :attribute field must be less than :value characters.", "The :attribute field must have less than :value items.")
	case "lte":
		return sized("The :attribute field must be less than or equal to :value.", "The :attribute field must be less than or equal to :value characters.", "The :attribute field must not have more than :value items.")
	case "in", "not_in", "exists":
		return "The selected :attribute is invalid."
	case "regex", "not_regex":
		return "The :attribute field format is invalid."
	case "confirmed":
		return "The :attribute field confirmation does not match."
	case "same":
		return "The :attribute field must match :other."
	case "different":
		return "The :attribute field and :other must be different."
	case "unique":
		return "The :attribute has already been taken."
	}
	return "The :attribute field is invalid."
}
