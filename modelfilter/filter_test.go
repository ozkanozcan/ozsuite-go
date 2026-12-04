package modelfilter_test

import (
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/modelfilter"
)

type log []string

func record(name string) modelfilter.Method[log] {
	return func(q log, value any) log { return append(q, fmt.Sprintf("%s=%v", name, value)) }
}

func newFilter() *modelfilter.Filter[log] {
	return modelfilter.New[log]().
		Method("name", record("name")).
		Method("company", record("company")).
		Method("firstName", record("firstName")).
		Method("first_name", record("first_name"))
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestKeysMapToMethodsInInputOrder(t *testing.T) {
	input := modelfilter.NewInput().Set("company_id", 7).Set("name", "Ada").Set("first_name", "G")
	applied := newFilter().Handle(nil, input)
	equal(t, applied.Query, log{"company=7", "name=Ada", "firstName=G"})
}

func TestUnknownKeysAreIgnored(t *testing.T) {
	applied := newFilter().Handle(nil, modelfilter.NewInput().Set("nothing", 1).Set("name", "x"))
	equal(t, applied.Query, log{"name=x"})
}

func TestIDSuffixAndCamelCaseCanBeSwitchedOff(t *testing.T) {
	f := modelfilter.New[log]().Method("company_id", record("company_id")).DropIDSuffix(false).ConvertToCamelCasedMethods(false)
	if f.DropsIDSuffix() || f.ConvertsToCamelCasedMethods() {
		t.Fatal("settings were not applied")
	}
	equal(t, f.FilterMethod("company_id"), "company_id")
	equal(t, f.Handle(nil, modelfilter.NewInput().Set("company_id", 1)).Query, log{"company_id=1"})
}

func TestEmptyInputIsRemovedUnlessAllowed(t *testing.T) {
	input := modelfilter.NewInput().Set("name", "").Set("company_id", nil).Set("first_name", []string{}).Set("zero", 0).Set("flag", false)
	strict := newFilter()
	if got := strict.Handle(nil, input).Query; len(got) != 0 {
		t.Errorf("strict filter called %v", got)
	}
	equal(t, strict.RemoveEmptyInput(input).Len(), 2)
	lenient := newFilter().AllowEmptyFilters(true)
	equal(t, lenient.Handle(nil, input).Query, log{"name=", "company=<nil>", "firstName=[]"})
}

func TestACustomIncludeRuleReplacesTheDefault(t *testing.T) {
	f := newFilter().IncludeInput(func(_ string, value any) bool { return value != "skip" })
	equal(t, f.Handle(nil, modelfilter.NewInput().Set("name", "skip").Set("company_id", 2)).Query, log{"company=2"})
}

func TestBlacklistStopsAMethodAndWhitelistRestoresIt(t *testing.T) {
	f := newFilter().BlacklistMethod("name")
	if !f.MethodIsBlacklisted("name") || f.MethodIsCallable("name") {
		t.Fatal("name should be blacklisted")
	}
	if got := f.Handle(nil, modelfilter.NewInput().Set("name", "x")).Query; len(got) != 0 {
		t.Errorf("called %v", got)
	}
	f.WhitelistMethod("name")
	if !f.MethodIsCallable("name") || f.MethodIsCallable("missing") {
		t.Fatal("callable state is wrong")
	}
	equal(t, len(f.Handle(nil, modelfilter.NewInput().Set("name", "x")).Query), 1)
}

func TestSetupRunsFirstAndCanPushInput(t *testing.T) {
	f := newFilter().Setup(func(q log, input *modelfilter.Input) log {
		input.Set("company_id", 9)
		return append(q, "setup")
	})
	applied := f.Handle(nil, modelfilter.NewInput().Set("name", "x"))
	equal(t, applied.Query, log{"setup", "name=x", "company=9"})
	// Pushed values are not part of the input that was used.
	equal(t, applied.Input.Len(), 1)
}

func TestAMethodCanReadOtherInput(t *testing.T) {
	f := modelfilter.New[log]().MethodWithInput("min", func(q log, value any, input *modelfilter.Input) log {
		return append(q, fmt.Sprintf("min=%v max=%v", value, input.GetOr("max", nil)))
	})
	equal(t, f.Handle(nil, modelfilter.NewInput().Set("min", 1).Set("max", 5)).Query, log{"min=1 max=5"})
}

func TestHandleDoesNotChangeItsInput(t *testing.T) {
	input := modelfilter.NewInput().Set("name", "x").Set("empty", "")
	newFilter().Setup(func(q log, in *modelfilter.Input) log { in.Set("extra", 1); return q }).Handle(nil, input)
	equal(t, input.Keys(), []string{"name", "empty"})
}

func withRelations() *modelfilter.Filter[log] {
	return newFilter().
		Relation(modelfilter.NewRelation("clients", func(q log, related, _ *modelfilter.Input) log {
			return append(q, fmt.Sprintf("clients:%v", related.Map()))
		}).Key("client_name", "name").Keys("email")).
		Relation(modelfilter.NewRelation("tags", func(q log, related, _ *modelfilter.Input) log {
			return append(q, fmt.Sprintf("tags:%d", related.Len()))
		}).Always())
}

func TestRelationInputIsAliasedAndEmptyValuesAreLeftOut(t *testing.T) {
	f := withRelations()
	input := modelfilter.NewInput().Set("client_name", "Acme").Set("email", "").Set("other", 1)
	equal(t, f.RelatedFilterInput("clients", input).Len(), 1)
	if !f.RelationUsesFilter("clients", input) || !f.RelationIsFilterable("clients", input) {
		t.Error("clients should be filterable")
	}
	if f.RelationIsLocal("clients") || !f.RelationIsLocal("tags") {
		t.Error("only tags is local")
	}
	equal(t, f.RelatedFilterInput("missing", input).Len(), 0)
	equal(t, f.Handle(nil, input).Query, log{"clients:map[name:Acme]", "tags:0"})
}

func TestARelationWithoutInputOrLocalConstraintsDoesNotRun(t *testing.T) {
	equal(t, withRelations().Handle(nil, modelfilter.NewInput().Set("name", "x")).Query, log{"name=x", "tags:0"})
}

func TestDisabledRelationsDoNotRun(t *testing.T) {
	f := withRelations().DisableRelations()
	if f.RelationsEnabled() {
		t.Fatal("relations should be off")
	}
	input := modelfilter.NewInput().Set("client_name", "Acme")
	equal(t, len(f.Handle(nil, input).Query), 0)
	// The relation step can still be called directly.
	equal(t, len(f.FilterRelations(nil, input)), 2)
	equal(t, len(f.EnableRelations().Handle(nil, input).Query), 2)
}

func TestARelationWithTheSameNameIsReplaced(t *testing.T) {
	f := withRelations().Relation(modelfilter.NewRelation("clients", func(q log, _, _ *modelfilter.Input) log { return q }).Always())
	equal(t, len(f.Relations()), 2)
}

func TestCloneIsIndependent(t *testing.T) {
	f := newFilter()
	c := f.Clone().BlacklistMethod("name").Method("extra", record("extra"))
	if f.MethodIsBlacklisted("name") || f.MethodIsCallable("extra") {
		t.Error("the original changed")
	}
	if !c.MethodIsBlacklisted("name") {
		t.Error("the clone did not change")
	}
}

func TestANilInputReadsAsEmpty(t *testing.T) {
	var input *modelfilter.Input
	equal(t, newFilter().Handle(nil, input).Query, log(nil))
	equal(t, input.Len(), 0)
	if _, ok := input.Get("x"); ok || input.Has("x") {
		t.Error("nil input has no keys")
	}
}

func TestInputSetReplacesInPlace(t *testing.T) {
	in := modelfilter.NewInput().Set("a", 1).Set("b", 2).Set("a", 3)
	equal(t, in.Keys(), []string{"a", "b"})
	v, _ := in.Get("a")
	equal(t, v, 3)
	in.Merge(modelfilter.NewInput().Set("c", 4).Set("a", 5))
	equal(t, in.Keys(), []string{"a", "b", "c"})
	equal(t, in.GetOr("a", nil), 5)
}

func TestInputFromValues(t *testing.T) {
	in := modelfilter.InputFromValues(url.Values{
		"name": {"Ada"}, "tags[]": {"a", "b"}, "ids": {"1", "2"}, "one[]": {"x"}, "empty": {},
	})
	equal(t, in.Keys(), []string{"ids", "name", "one", "tags"})
	equal(t, in.GetOr("tags", nil), []string{"a", "b"})
	equal(t, in.GetOr("one", nil), []string{"x"})
	equal(t, in.GetOr("name", nil), "Ada")
	equal(t, modelfilter.InputFromMap(map[string]any{"b": 1, "a": 2}).Keys(), []string{"a", "b"})
}

type stringer struct{ text string }

func (s *stringer) String() string { return s.text }

func TestQueryValuesFlattenLikeHTTPBuildQuery(t *testing.T) {
	var nilStringer *stringer
	in := modelfilter.NewInput().
		Set("name", "Ada Lovelace").
		Set("tags", []string{"a", "b"}).
		Set("range", map[string]any{"from": 1, "to": 5}).
		Set("active", true).
		Set("off", false).
		Set("gone", nil).
		Set("who", &stringer{"x"}).
		Set("nobody", nilStringer).
		Set("n", int64(3))
	got := in.QueryValues()
	want := url.Values{
		"name": {"Ada Lovelace"}, "tags[0]": {"a"}, "tags[1]": {"b"}, "range[from]": {"1"}, "range[to]": {"5"},
		"active": {"1"}, "off": {"0"}, "who": {"x"}, "n": {"3"},
	}
	equal(t, got, want)
}

func TestDefaultInclude(t *testing.T) {
	var nilPtr *string
	empty := ""
	for value, want := range map[string]bool{"x": true} {
		_ = value
		_ = want
	}
	cases := []struct {
		value any
		want  bool
	}{
		{nil, false}, {"", false}, {"a", true}, {0, true}, {false, true}, {[]string{}, false}, {[]int{1}, true},
		{map[string]any{}, false}, {nilPtr, false}, {&empty, false}, {[0]int{}, false},
	}
	for _, c := range cases {
		if got := modelfilter.DefaultInclude(c.value); got != c.want {
			t.Errorf("DefaultInclude(%#v) = %v, want %v", c.value, got, c.want)
		}
	}
}

func TestValueHelpers(t *testing.T) {
	text := "12"
	if s, ok := modelfilter.String(7); !ok || s != "7" {
		t.Error("String(7)")
	}
	if _, ok := modelfilter.String(nil); ok {
		t.Error("String(nil)")
	}
	if _, ok := modelfilter.String([]string{"a"}); ok {
		t.Error("String(list)")
	}
	if n, ok := modelfilter.Int(&text); !ok || n != 12 {
		t.Error("Int(*string)")
	}
	if n, ok := modelfilter.Int(" 7 "); !ok || n != 7 {
		t.Error("Int(' 7 ')")
	}
	if _, ok := modelfilter.Int(1.5); ok {
		t.Error("Int(1.5)")
	}
	if n, ok := modelfilter.Int(float64(3)); !ok || n != 3 {
		t.Error("Int(3.0)")
	}
	if _, ok := modelfilter.Int("x"); ok {
		t.Error("Int(x)")
	}
	if f, ok := modelfilter.Float("1.5"); !ok || f != 1.5 {
		t.Error("Float")
	}
	for in, want := range map[any]bool{"1": true, "TRUE": true, "on": true, "no": false, "0": false, false: false, 2: true} {
		if got, ok := modelfilter.Bool(in); !ok || got != want {
			t.Errorf("Bool(%v) = %v,%v", in, got, ok)
		}
	}
	if _, ok := modelfilter.Bool("maybe"); ok {
		t.Error("Bool(maybe)")
	}
	equal(t, modelfilter.Strings([]any{"a", 2, nil}), []string{"a", "2"})
	equal(t, modelfilter.Strings("x"), []string{"x"})
	equal(t, modelfilter.Strings(nil), []string(nil))
}

func TestNaming(t *testing.T) {
	equal(t, modelfilter.Studly("my_awesome-key"), "MyAwesomeKey")
	equal(t, modelfilter.Camel("my_awesome_key"), "myAwesomeKey")
	equal(t, modelfilter.Camel("Name"), "name")
	equal(t, modelfilter.Camel(""), "")
	equal(t, modelfilter.Snake("UserProfileFilter"), "user_profile_filter")
	equal(t, modelfilter.Snake("APIUserFilter"), "api_user_filter")
	equal(t, modelfilter.Snake("Oauth2ClientFilter"), "oauth2_client_filter")
	equal(t, modelfilter.Snake("user_filter"), "user_filter")
	cases := []struct {
		key           string
		dropID, camel bool
		want          string
	}{
		{"company_id", true, true, "company"},
		{"company_id", false, true, "companyId"},
		{"first_name", true, true, "firstName"},
		{"first_name", true, false, "first_name"},
		{"my.dotted.key", true, false, "mydottedkey"},
		{"id", true, true, "id"},
		{"_id", true, true, ""},
	}
	for _, c := range cases {
		if got := modelfilter.FilterMethodName(c.key, c.dropID, c.camel); got != c.want {
			t.Errorf("FilterMethodName(%q, %v, %v) = %q, want %q", c.key, c.dropID, c.camel, got, c.want)
		}
	}
}

func TestParseFilterName(t *testing.T) {
	n, err := modelfilter.ParseFilterName("user_profile")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, n, modelfilter.FilterName{Class: "UserProfileFilter", Function: "NewUserProfileFilter", Model: "UserProfile", File: "user_profile_filter.go", Directories: []string{}})
	n, err = modelfilter.ParseFilterName(`Admin\Reports/UserFilter`)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, n.Class, "UserFilter")
	equal(t, n.Model, "User")
	equal(t, n.Directories, []string{"admin", "reports"})
	equal(t, n.RelativePath(), "admin/reports/user_filter.go")
	for _, bad := range []string{"", "a//b", "../x", "9lives", "a b", "Filter", "a/Filter"} {
		if _, err := modelfilter.ParseFilterName(bad); err == nil || !strings.Contains(err.Error(), "invalid filter name") {
			t.Errorf("%q should be rejected, got %v", bad, err)
		}
	}
}

func TestRenderStub(t *testing.T) {
	name, _ := modelfilter.ParseFilterName("user")
	values := modelfilter.StubValues{Name: name, Package: "filters", ModelImport: "example.com/app/models"}
	out := modelfilter.RenderStub(modelfilter.DefaultStub, values)
	for _, want := range []string{
		"package filters",
		`"example.com/app/models"`,
		"func NewUserFilter() *modelfilter.Filter[models.User] {",
		"return modelfilter.NewFilter[models.User]()",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stub output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "{{") {
		t.Errorf("placeholders left:\n%s", out)
	}
	equal(t, modelfilter.RenderStub("{{class}} {{unknown}}", values), "UserFilter {{unknown}}")
}

func TestPackageName(t *testing.T) {
	equal(t, modelfilter.PackageName("app/Filters"), "filters")
	equal(t, modelfilter.PackageName(`app\model-filters`), "modelfilters")
	equal(t, modelfilter.PackageName("9"), "filters")
	equal(t, modelfilter.PackageName(""), "filters")
}
