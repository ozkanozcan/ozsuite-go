package lighthouse_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

func rules(t *testing.T, path string, kind lighthouse.ValueKind, specs ...string) lighthouse.FieldRules {
	t.Helper()
	fr := lighthouse.FieldRules{Path: path, Kind: kind}
	for _, spec := range specs {
		rule, err := lighthouse.ParseRule(spec)
		if err != nil {
			t.Fatal(err)
		}
		fr.Rules = append(fr.Rules, rule)
	}
	return fr
}

func TestDefaultValidatorRules(t *testing.T) {
	v := lighthouse.DefaultValidator{}
	str, num, list := lighthouse.KindString, lighthouse.KindNumber, lighthouse.KindList
	cases := []struct {
		input map[string]any
		rule  lighthouse.FieldRules
		want  []string
	}{
		{map[string]any{}, rules(t, "name", str, "required"), []string{"The name field is required."}},
		{map[string]any{"name": nil}, rules(t, "name", str, "nullable", "min:3"), nil},
		{map[string]any{"name": 5}, rules(t, "name", str, "string"), []string{"The name field must be a string."}},
		{map[string]any{"age": "x"}, rules(t, "age", str, "integer"), []string{"The age field must be an integer."}},
		{map[string]any{"age": "1.5"}, rules(t, "age", str, "numeric"), nil},
		{map[string]any{"ok": "yes"}, rules(t, "ok", str, "boolean"), []string{"The ok field must be true or false."}},
		{map[string]any{"age": int64(3)}, rules(t, "age", num, "min:5"), []string{"The age field must be at least 5."}},
		{map[string]any{"tags": []any{1, 2, 3}}, rules(t, "tags", list, "max:2"), []string{"The tags field must not have more than 2 items."}},
		{map[string]any{"code": "abcd"}, rules(t, "code", str, "between:1,3"), []string{"The code field must be between 1 and 3 characters."}},
		{map[string]any{"code": "ab"}, rules(t, "code", str, "size:3"), []string{"The code field must be 3 characters."}},
		{map[string]any{"role": "x"}, rules(t, "role", str, "in:a,b"), []string{"The selected role is invalid."}},
		{map[string]any{"role": "a"}, rules(t, "role", str, "not_in:a,b"), []string{"The selected role is invalid."}},
		{map[string]any{"slug": "A-1"}, rules(t, "slug", str, "regex:/^[a-z0-9-]+$/"), []string{"The slug field format is invalid."}},
		{map[string]any{"slug": "A-1"}, rules(t, "slug", str, "regex:/^[a-z0-9-]+$/i"), nil},
		{map[string]any{"site": "nope"}, rules(t, "site", str, "url"), []string{"The site field must be a valid URL."}},
		{map[string]any{"id": "123"}, rules(t, "id", str, "uuid"), []string{"The id field must be a valid UUID."}},
		{map[string]any{"day": "2026-13-01"}, rules(t, "day", str, "date"), []string{"The day field must be a valid date."}},
		{map[string]any{"password": "a", "password_confirmation": "b"}, rules(t, "password", str, "confirmed"), []string{"The password field confirmation does not match."}},
		{map[string]any{"a": "x", "b": "y"}, rules(t, "a", str, "same:b"), []string{"The a field must match b."}},
		{map[string]any{"a": "x", "b": "x"}, rules(t, "a", str, "different:b"), []string{"The a field and b must be different."}},
		{map[string]any{"b": "x"}, rules(t, "a", str, "required_with:b"), []string{"The a field is required when b is present."}},
		{map[string]any{}, rules(t, "first_name", str, "required_without:email"), []string{"The first name field is required when email is not present."}},
		{map[string]any{"email": "x@y.z"}, rules(t, "first_name", str, "required_without:email"), nil},
		{map[string]any{"email": "a@b"}, rules(t, "email", str, "email"), []string{"The email field must be a valid email address."}},
	}
	for _, c := range cases {
		got, err := v.Validate(context.Background(), c.input, []lighthouse.FieldRules{c.rule})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got[c.rule.Path], c.want) {
			t.Errorf("%v on %v: got %v, want %v", c.rule.Rules, c.input, got[c.rule.Path], c.want)
		}
	}
}

func TestDefaultValidatorCustomMessageAndAttribute(t *testing.T) {
	fr := rules(t, "input.name", lighthouse.KindString, "required", "max:3")
	fr.Attribute = "full name"
	fr.Messages = map[string]string{"required": "Name please, :attribute."}
	got, _ := lighthouse.DefaultValidator{}.Validate(context.Background(), map[string]any{"input": map[string]any{}}, []lighthouse.FieldRules{fr})
	if want := []string{"Name please, full name."}; !reflect.DeepEqual(got["input.name"], want) {
		t.Fatalf("got %v", got)
	}
}

func TestDefaultValidatorDatabaseRules(t *testing.T) {
	db := openDB(t)
	ctx := lighthouse.WithDataSource(context.Background(), lighthouse.NewSQLSource(db, lighthouse.SQLOptions{}))
	v := lighthouse.DefaultValidator{}
	check := func(input map[string]any, fr lighthouse.FieldRules) []string {
		got, err := v.Validate(ctx, input, []lighthouse.FieldRules{fr})
		if err != nil {
			t.Fatal(err)
		}
		return got[fr.Path]
	}
	if got := check(map[string]any{"email": "taylor@example.com"}, rules(t, "email", lighthouse.KindString, "unique:users")); len(got) != 1 {
		t.Fatalf("unique: %v", got)
	}
	if got := check(map[string]any{"email": "taylor@example.com"}, rules(t, "email", lighthouse.KindString, "unique:users,email,1")); got != nil {
		t.Fatalf("unique ignoring id 1: %v", got)
	}
	if got := check(map[string]any{"user": int64(9)}, rules(t, "user", lighthouse.KindNumber, "exists:users,id")); len(got) != 1 {
		t.Fatalf("exists: %v", got)
	}
	if got := check(map[string]any{"user": int64(2)}, rules(t, "user", lighthouse.KindNumber, "exists:users,id")); got != nil {
		t.Fatalf("exists: %v", got)
	}
}

func TestParseRule(t *testing.T) {
	if r, _ := lighthouse.ParseRule("in:a, b"); !reflect.DeepEqual(r.Params, []string{"a", "b"}) {
		t.Fatal(r)
	}
	if r, _ := lighthouse.ParseRule("regex:/^a,b$/"); !reflect.DeepEqual(r.Params, []string{"/^a,b$/"}) {
		t.Fatal(r)
	}
	if _, err := lighthouse.ParseRule("max"); err == nil {
		t.Fatal("max needs a parameter")
	}
	if _, err := lighthouse.ParseRule("no_such_rule"); err == nil {
		t.Fatal("unknown rules fail")
	}
}

func TestAbilitiesGate(t *testing.T) {
	gate := lighthouse.Abilities{
		"update": func(ctx context.Context, c lighthouse.GateCheck) (bool, error) { return c.User != nil, nil },
	}
	if ok, _ := gate.Check(context.Background(), lighthouse.GateCheck{Ability: "update", User: 1}); !ok {
		t.Fatal("update should be allowed")
	}
	if ok, _ := gate.Check(context.Background(), lighthouse.GateCheck{Ability: "delete", User: 1}); ok {
		t.Fatal("unknown abilities are denied")
	}
}
