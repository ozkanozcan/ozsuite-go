package revisionable_test

import (
	"reflect"
	"testing"

	r "github.com/ozkanozcan/ozsuite-go/revisionable"
)

func s(v string) *string { return &v }

func change(key string, old, new *string) r.FieldChange {
	return r.FieldChange{Key: key, Old: old, New: new}
}

func text(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestIsRevisionable(t *testing.T) {
	tests := []struct {
		name string
		opts r.Options
		col  string
		want bool
	}{
		{"default tracks all", r.Options{}, "title", true},
		{"keep lists only", r.Options{Keep: []string{"title"}}, "body", false},
		{"keep includes", r.Options{Keep: []string{"title"}}, "title", true},
		{"dont keep excludes", r.Options{DontKeep: []string{"category_id"}}, "category_id", false},
		{"dont keep others", r.Options{DontKeep: []string{"category_id"}}, "title", true},
		{"keep wins", r.Options{Keep: []string{"title"}, DontKeep: []string{"title"}}, "title", true},
	}
	for _, tc := range tests {
		if got := tc.opts.IsRevisionable(tc.col); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
	var o r.Options
	o.DisableField("views")
	if o.IsRevisionable("views") || !o.IsRevisionable("title") {
		t.Error("DisableField")
	}
}

func TestPlanUpdateKeepsChangedRevisionableColumns(t *testing.T) {
	opts := r.Options{DontKeep: []string{"views"}}
	uid := int64(9)
	plan := opts.PlanUpdate([]r.FieldChange{
		change("title", s("A"), s("B")),
		change("views", s("1"), s("2")),
		change("same", s("x"), s("x")),
		change("nothing", nil, nil),
		change("null_to_value", nil, s("1")),
	}, 0, &uid, nil)
	if plan.Prune != 0 || len(plan.Revisions) != 2 {
		t.Fatalf("plan %+v", plan)
	}
	if plan.Revisions[0].Key != "title" || text(plan.Revisions[0].OldValue) != "A" || text(plan.Revisions[0].NewValue) != "B" || *plan.Revisions[0].UserID != 9 {
		t.Errorf("first %+v", plan.Revisions[0])
	}
	if plan.Revisions[1].OldValue != nil {
		t.Error("null old value")
	}
}

func TestDisabledModelRecordsNothing(t *testing.T) {
	plan := r.Options{Disabled: true}.PlanUpdate([]r.FieldChange{change("a", s("1"), s("2"))}, 0, nil, nil)
	if len(plan.Revisions) != 0 {
		t.Error("recorded")
	}
}

func TestAdditionalFieldsAreCarried(t *testing.T) {
	extra := map[string]*string{"account_id": s("5")}
	plan := r.Options{}.PlanUpdate([]r.FieldChange{change("a", s("1"), s("2")), change("b", s("1"), s("2"))}, 0, nil, extra)
	for _, rev := range plan.Revisions {
		if !reflect.DeepEqual(rev.Additional, extra) {
			t.Error("additional")
		}
	}
}

func TestHistoryLimit(t *testing.T) {
	opts := r.Options{HistoryLimit: 3}
	changes := []r.FieldChange{change("title", s("A"), s("B"))}
	if len(opts.PlanUpdate(changes, 2, nil, nil).Revisions) != 1 {
		t.Error("below limit")
	}
	if len(opts.PlanUpdate(changes, 3, nil, nil).Revisions) != 0 || len(opts.PlanUpdate(changes, 7, nil, nil).Revisions) != 0 {
		t.Error("limit reached must stop")
	}
	if !(r.Options{HasLimit: true}).LimitReached(0) {
		t.Error("limit of zero")
	}
	if (r.Options{}).LimitReached(100) {
		t.Error("no limit")
	}
}

func TestCleanupPrunesAsManyAsItAdds(t *testing.T) {
	opts := r.Options{HistoryLimit: 3, Cleanup: true}
	plan := opts.PlanUpdate([]r.FieldChange{change("a", s("1"), s("2")), change("b", s("1"), s("2"))}, 3, nil, nil)
	if len(plan.Revisions) != 2 || plan.Prune != 2 {
		t.Errorf("plan %+v", plan)
	}
	if opts.PlanUpdate([]r.FieldChange{change("a", s("1"), s("2"))}, 2, nil, nil).Prune != 0 {
		t.Error("below limit prunes nothing")
	}
	none := (r.Options{HistoryLimit: 1, Cleanup: true, Keep: []string{"title"}}).PlanUpdate([]r.FieldChange{change("body", s("1"), s("2"))}, 5, nil, nil)
	if none.Prune != 0 || len(none.Revisions) != 0 {
		t.Error("nothing recorded, nothing pruned")
	}
}

func TestCreationAndForceDelete(t *testing.T) {
	created := s("2026-12-03 10:00:00")
	if (r.Options{}).PlanCreated("created_at", created, nil, nil) != nil {
		t.Error("creations are off by default")
	}
	uid := int64(4)
	rev := (r.Options{CreationsEnabled: true}).PlanCreated("created_at", created, &uid, nil)
	if rev == nil || rev.Key != "created_at" || rev.OldValue != nil || text(rev.NewValue) != *created || *rev.UserID != 4 {
		t.Errorf("created %+v", rev)
	}
	if (r.Options{}).PlanForceDeleted("created_at", created, nil, nil) != nil {
		t.Error("force deletes are off by default")
	}
	del := (r.Options{ForceDeleteEnabled: true}).PlanForceDeleted("created_at", created, nil, nil)
	if del == nil || text(del.OldValue) != *created || del.NewValue != nil {
		t.Errorf("deleted %+v", del)
	}
}

func TestNormalizeJSON(t *testing.T) {
	if got := r.NormalizeJSON("{ \"b\" : 1,\n \"a\" : {\"z\":1,\"y\":[3,{\"d\":1,\"c\":2}]} }"); got != `{"a":{"y":[3,{"c":2,"d":1}],"z":1},"b":1}` {
		t.Errorf("got %s", got)
	}
	for _, plain := range []string{"hello", "42", `"quoted"`, "{broken"} {
		if r.NormalizeJSON(plain) != plain {
			t.Errorf("%q changed", plain)
		}
	}
}

func TestFormatValue(t *testing.T) {
	f := map[string]string{
		"title":    "string:<strong>%s</strong>",
		"min":      "string:Min: %s%%",
		"public":   "boolean:No|Yes",
		"odd":      "boolean:One",
		"channel":  "options:search.On the search|network.In networks",
		"deleted":  "isEmpty:Active|Deleted",
		"note":     "isEmpty:Nothing|%s",
		"nocolon":  "no colon here",
		"unknown":  "unknown:thing",
		"modified": "datetime:m/d/Y g:i A",
	}
	tests := []struct {
		key  string
		in   *string
		want string
	}{
		{"title", s("Hi"), "<strong>Hi</strong>"},
		{"title", nil, "<strong></strong>"},
		{"min", s("5"), "Min: 5%"},
		{"public", s("1"), "Yes"},
		{"public", s("0"), "No"},
		{"public", nil, "No"},
		{"odd", s("1"), "Yes"},
		{"channel", s("search"), "On the search"},
		{"channel", s("network"), "In networks"},
		{"channel", s("other"), "undefined"},
		{"channel", nil, "undefined"},
		{"deleted", nil, "Active"},
		{"deleted", s(""), "Active"},
		{"deleted", s("2026-01-01"), "Deleted"},
		{"note", nil, "Nothing"},
		{"note", s("hi"), "hi"},
		{"nocolon", s("v"), "v"},
		{"unknown", s("v"), "v"},
		{"other", s("v"), "v"},
		{"modified", s("2026-12-03 14:05:00"), "12/03/2026 2:05 PM"},
		{"modified", s("2026-12-03 00:30:00"), "12/03/2026 12:30 AM"},
		{"modified", s("not a date"), "not a date"},
		{"modified", s("2026-02-30"), "2026-02-30"},
	}
	for _, tc := range tests {
		if got := text(r.FormatValue(tc.key, tc.in, f)); got != tc.want {
			t.Errorf("%s(%s): got %q want %q", tc.key, text(tc.in), got, tc.want)
		}
	}
	if r.FormatValue("modified", nil, f) != nil || r.FormatValue("modified", s(""), f) != nil {
		t.Error("empty datetime must be nil")
	}
	if r.FormatValue("unknown", nil, f) != nil {
		t.Error("unknown method keeps nil")
	}
}

func TestDatetimeFormats(t *testing.T) {
	f := func(pattern string) map[string]string { return map[string]string{"at": "datetime:" + pattern} }
	tests := []struct{ pattern, in, want string }{
		{"D, d M Y H:i:s", "2026-12-03 14:05:09", "Thu, 03 Dec 2026 14:05:09"},
		{"l jS \\o\\f F Y", "2026-12-01 10:00:00", "Tuesday 1st of December 2026"},
		{"l jS \\o\\f F Y", "2026-12-22", "Tuesday 22nd of December 2026"},
		{"Y-m-d\\TH:i:sP", "2026-12-03T14:05:00+02:00", "2026-12-03T14:05:00+02:00"},
		{"Y-m-d\\TH:i:sP", "2026-12-03 14:05:00", "2026-12-03T14:05:00+00:00"},
		{"N w z t L y G h a", "2024-02-29 15:04:05", "4 4 59 29 1 24 15 03 pm"},
		{"U", "1970-01-02 00:00:00", "86400"},
		{"U", "1970-01-02T01:00:00+01:00", "86400"},
		{"c", "2026-12-03 14:05:00", "2026-12-03T14:05:00+00:00"},
	}
	for _, tc := range tests {
		if got := text(r.FormatValue("at", s(tc.in), f(tc.pattern))); got != tc.want {
			t.Errorf("%s of %s: got %q want %q", tc.pattern, tc.in, got, tc.want)
		}
	}
}

func TestFieldNames(t *testing.T) {
	opts := r.Options{FormattedFieldNames: map[string]string{"small_name": "Nickname"}}
	tests := map[string]string{
		"small_name":     "Nickname",
		"plan_id":        "plan",
		"title":          "title",
		"_id":            "_id",
		"user_id_backup": "user_backup",
	}
	for key, want := range tests {
		if got := r.FieldName(key, opts); got != want {
			t.Errorf("%s: got %q", key, got)
		}
	}
	if !r.IsRelatedKey("plan_id") || r.IsRelatedKey("plan_ids") || r.IsRelatedKey("grid") {
		t.Error("IsRelatedKey")
	}
	if r.RelatedName("published_status_id") != "published_status" || r.RelatedName("title") != "title" {
		t.Error("RelatedName")
	}
}

func TestDisplayValue(t *testing.T) {
	opts := r.Options{FormattedFields: map[string]string{"public": "boolean:No|Yes"}, NullString: "none", UnknownString: "gone"}
	tests := []struct {
		key     string
		raw     *string
		related r.Related
		acc     *string
		want    string
	}{
		{"public", s("1"), r.Related{}, nil, "Yes"},
		{"title", s("x"), r.Related{}, nil, "x"},
		{"title", s("x"), r.Related{}, s("X!"), "X!"},
		{"plan_id", s("3"), r.Related{Kind: r.Named, Name: "bronze"}, nil, "bronze"},
		{"plan_id", s("3"), r.Related{Kind: r.Missing}, nil, "gone"},
		{"plan_id", nil, r.Related{Kind: r.Empty}, nil, "none"},
	}
	for _, tc := range tests {
		if got := text(r.DisplayValue(tc.key, tc.raw, opts, tc.related, tc.acc)); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.key, got, tc.want)
		}
	}
	if r.DisplayValue("title", nil, opts, r.Related{}, nil) != nil {
		t.Error("nil stays nil")
	}
	d := (r.Options{}).WithDefaults()
	if d.NullString != "nothing" || d.UnknownString != "unknown" {
		t.Error("defaults")
	}
}
