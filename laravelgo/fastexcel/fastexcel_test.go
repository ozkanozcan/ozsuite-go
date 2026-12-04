package fastexcel_test

import (
	"bytes"
	"errors"
	"iter"
	"net/url"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/fastexcel"
)

type user struct {
	ID   int    `excel:"id"`
	Name string `excel:"name"`
}

var users = []user{{1, "Ada"}, {2, "Alan"}, {3, "Grace"}}

type importForm struct {
	File *web.Upload `json:"file"`
}

func newApp(t testing.TB, pkg *fastexcel.Package, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Get("/users.xlsx", func(r *web.Request) *web.Response {
				return fastexcel.Download(fastexcel.From(r), "users.xlsx", fastexcel.NewSheet("Users", users))
			})
			route.Get("/users.csv", func(r *web.Request) *web.Response {
				return fastexcel.Download(fastexcel.From(r), "users.csv", fastexcel.NewSheet("", users))
			})
			route.Get("/users.ods", func(r *web.Request) *web.Response {
				return fastexcel.Download(fastexcel.From(r), "users.ods", fastexcel.NewSheet("Users", users))
			})
			route.Get("/export", func(r *web.Request) *web.Response {
				return fastexcel.Download(fastexcel.From(r), "export", fastexcel.NewSheet("", users))
			})
			route.Get("/unicode", func(r *web.Request) *web.Response {
				return fastexcel.Download(fastexcel.From(r), "ünï cödé.csv", fastexcel.NewSheet("", users))
			})
			route.Get("/two.csv", func(r *web.Request) *web.Response {
				return fastexcel.Download(fastexcel.From(r), "two.csv", fastexcel.NewSheet("a", users), fastexcel.NewSheet("b", users))
			})
			route.Get("/cursor.csv", func(r *web.Request) *web.Response {
				cursor := func(yield func(user, error) bool) {
					for _, u := range users {
						if !yield(u, nil) {
							return
						}
					}
				}

				return fastexcel.Download(fastexcel.From(r), "cursor.csv",
					fastexcel.Sheet{Rows: fastexcel.FromSeq2(iter.Seq2[user, error](cursor))})
			})
			route.Post("/import", func(r *web.Request) *web.Response {
				form, err := r.Bind[importForm]()
				if err != nil || form.File == nil {
					return web.Text("no file").WithStatus(422)
				}
				rows, err := fastexcel.ImportUpload(fastexcel.From(r), form.File)
				if err != nil {
					return web.Fail(err)
				}
				var names []string
				for _, row := range rows {
					names = append(names, row.String("name"))
				}

				return web.Text(strings.Join(names, ","))
			})
			route.Post("/import-sheets", func(r *web.Request) *web.Response {
				form, _ := r.Bind[importForm]()
				all, err := fastexcel.ImportUploadSheets(fastexcel.From(r), form.File)
				if err != nil {
					return web.Fail(err)
				}
				var names []string
				for _, s := range all {
					names = append(names, s.Name)
				}

				return web.Text(strings.Join(names, ","))
			})
		}},
	}, with...)
}

func env(vars map[string]string) laraveltest.Option { return laraveltest.Env(vars) }

func TestDefaultsApplyWithoutAnyEnvironment(t *testing.T) {
	client := newApp(t, fastexcel.New())
	x := fastexcel.From(client.Context())
	var buf bytes.Buffer
	if err := x.Export(&buf, fastexcel.FormatCSV, fastexcel.NewSheet("", users)); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "\xEF\xBB\xBFid,name\n1,Ada\n2,Alan\n3,Grace\n" {
		t.Fatalf("got %q", got)
	}
	def := fastexcel.DefaultConfig()
	if def.CSV != fastexcel.DefaultCSV() || def.EscapeFormulas || def.AutoSize || def.AutoSizeMax != 60 || def.HidePrefix != "" {
		t.Fatalf("DefaultConfig = %+v", def)
	}
}

func TestSettingsComeFromTheEnvironment(t *testing.T) {
	client := newApp(t, fastexcel.New(), env(map[string]string{
		"FASTEXCEL_CSV_DELIMITER": "tab",
		"FASTEXCEL_CSV_ENCLOSURE": "'",
		"FASTEXCEL_CSV_BOM":       "false",
		"FASTEXCEL_HIDE_PREFIX":   "_",
	}))
	x := fastexcel.From(client.Context())
	var buf bytes.Buffer
	rows := []fastexcel.Row{fastexcel.NewRow("a", "x\ty", "_hidden", 1, "b", "it's")}
	if err := x.Export(&buf, fastexcel.FormatCSV, fastexcel.NewSheet("", rows)); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "a\tb\n'x\ty'\t'it''s'\n"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	// escape formulas and auto size apply to xlsx
	client = newApp(t, fastexcel.New(), env(map[string]string{
		"FASTEXCEL_ESCAPE_FORMULAS": "true",
		"FASTEXCEL_AUTOSIZE":        "true",
		"FASTEXCEL_AUTOSIZE_MAX":    "10",
		"FASTEXCEL_CSV_DELIMITER":   `\t`,
		"FASTEXCEL_CSV_ENCODING":    "windows-1254",
	}))
	x = fastexcel.From(client.Context())
	buf.Reset()
	if err := x.Export(&buf, fastexcel.FormatXLSX, fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("f", "=1+1", "long", strings.Repeat("z", 50))})); err != nil {
		t.Fatal(err)
	}
	got, err := fastexcel.NewExcel().Import(&buf, fastexcel.FormatXLSX)
	if err != nil || got[0].String("f") != "=1+1" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestConfigureFunctionsRunAfterTheEnvironment(t *testing.T) {
	client := newApp(t, fastexcel.New(func(c *fastexcel.Config) { c.CSV.Delimiter = '|'; c.CSV.BOM = false }),
		env(map[string]string{"FASTEXCEL_CSV_DELIMITER": ";"}))
	var buf bytes.Buffer
	_ = fastexcel.From(client.Context()).Export(&buf, fastexcel.FormatCSV, fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("a", 1, "b", 2)}))
	if buf.String() != "a|b\n1|2\n" {
		t.Fatalf("got %q", buf.String())
	}
}

func TestInvalidSettingsStopTheApplication(t *testing.T) {
	cases := map[string]map[string]string{
		"delimiter":      {"FASTEXCEL_CSV_DELIMITER": "ab"},
		"enclosure":      {"FASTEXCEL_CSV_ENCLOSURE": "ab"},
		"same":           {"FASTEXCEL_CSV_DELIMITER": ";", "FASTEXCEL_CSV_ENCLOSURE": ";"},
		"encoding":       {"FASTEXCEL_CSV_ENCODING": "klingon"},
		"autosize max":   {"FASTEXCEL_AUTOSIZE": "true", "FASTEXCEL_AUTOSIZE_MAX": "999"},
		"autosize float": {"FASTEXCEL_AUTOSIZE_MAX": "wide"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(vars),
				Packages: []laravel.Package{fastexcel.New()},
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
		})
	}
}

func TestRegisterCanRunMoreThanOnce(t *testing.T) {
	pkg := fastexcel.New()
	newApp(t, pkg)
	newApp(t, pkg)
	if pkg.Excel() == nil {
		t.Fatal("Excel is nil")
	}
}

func TestExcelBeforeRegisterHasTheLibraryDefaults(t *testing.T) {
	if fastexcel.New().Excel() == nil {
		t.Fatal("Excel is nil")
	}
}

func TestFromReturnsIndependentInstances(t *testing.T) {
	client := newApp(t, fastexcel.New())
	a := fastexcel.From(client.Context()).WithoutHeaders()
	b := fastexcel.From(client.Context())
	var bufA, bufB bytes.Buffer
	sheet := fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("h", 1)})
	_ = a.Export(&bufA, fastexcel.FormatCSV, sheet)
	sheet = fastexcel.NewSheet("", []fastexcel.Row{fastexcel.NewRow("h", 1)})
	_ = b.Export(&bufB, fastexcel.FormatCSV, sheet)
	if strings.Contains(bufA.String(), "h\n") || !strings.Contains(bufB.String(), "h\n") {
		t.Fatalf("a=%q b=%q", bufA.String(), bufB.String())
	}
}

func TestFromPanicsWithoutThePackage(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	fastexcel.From(client.Context())
}

func TestDownloadXLSX(t *testing.T) {
	client := newApp(t, fastexcel.New())
	res := client.Get("/api/users.xlsx").AssertOK().
		AssertHeader("Content-Type", fastexcel.FormatXLSX.ContentType()).
		AssertHeaderContains("Content-Disposition", `attachment; filename="users.xlsx"`)
	rows, err := fastexcel.NewExcel().Import(strings.NewReader(res.Body), fastexcel.FormatXLSX)
	if err != nil || len(rows) != 3 || rows[2].String("name") != "Grace" {
		t.Fatalf("%v %v", rows, err)
	}
	all, _ := fastexcel.NewExcel().ImportSheets(strings.NewReader(res.Body), fastexcel.FormatXLSX)
	if all[0].Name != "Users" {
		t.Fatalf("sheet name %q", all[0].Name)
	}
}

func TestDownloadCSVAndODSAndDefaultFormat(t *testing.T) {
	client := newApp(t, fastexcel.New())
	res := client.Get("/api/users.csv").AssertOK().AssertHeader("Content-Type", "text/csv; charset=utf-8")
	if !strings.HasPrefix(res.Body, "\xEF\xBB\xBFid,name\n1,Ada\n") {
		t.Fatalf("csv body %q", res.Body)
	}
	res = client.Get("/api/users.ods").AssertOK().AssertHeader("Content-Type", fastexcel.FormatODS.ContentType())
	if rows, err := fastexcel.NewExcel().Import(strings.NewReader(res.Body), fastexcel.FormatODS); err != nil || len(rows) != 3 {
		t.Fatalf("%v %v", rows, err)
	}
	// a name without a known suffix exports as xlsx
	res = client.Get("/api/export").AssertOK().AssertHeader("Content-Type", fastexcel.FormatXLSX.ContentType())
	if rows, err := fastexcel.NewExcel().Import(strings.NewReader(res.Body), fastexcel.FormatXLSX); err != nil || len(rows) != 3 {
		t.Fatalf("%v %v", rows, err)
	}
	// non-ASCII names get an RFC 6266 filename*
	client.Get("/api/unicode").AssertOK().AssertHeaderContains("Content-Disposition", "filename*=UTF-8''")
	client.Get("/api/cursor.csv").AssertOK()
}

func TestDownloadValidationFailsBeforeStreaming(t *testing.T) {
	client := newApp(t, fastexcel.New())
	client.Get("/api/two.csv").AssertInternalServerError()
}

func upload(content []byte, name string) webtest.File {
	return webtest.File{Field: "file", Name: name, Content: content}
}

func TestImportUpload(t *testing.T) {
	client := newApp(t, fastexcel.New())
	for _, format := range []struct {
		name string
		f    fastexcel.Format
	}{{"people.xlsx", fastexcel.FormatXLSX}, {"people.csv", fastexcel.FormatCSV}, {"PEOPLE.ODS", fastexcel.FormatODS}} {
		var buf bytes.Buffer
		if err := fastexcel.NewExcel().Export(&buf, format.f, fastexcel.NewSheet("People", users)); err != nil {
			t.Fatal(err)
		}
		client.Upload("/api/import", url.Values{}, upload(buf.Bytes(), format.name)).AssertOK().AssertSee("Ada,Alan,Grace")
	}

	// no usable suffix: the content is sniffed
	var buf bytes.Buffer
	_ = fastexcel.NewExcel().Export(&buf, fastexcel.FormatXLSX, fastexcel.NewSheet("People", users))
	client.Upload("/api/import", url.Values{}, upload(buf.Bytes(), "blob")).AssertOK().AssertSee("Ada,Alan,Grace")

	var multi bytes.Buffer
	_ = fastexcel.NewExcel().Export(&multi, fastexcel.FormatXLSX, fastexcel.NewSheet("One", users), fastexcel.NewSheet("Two", users))
	client.Upload("/api/import-sheets", url.Values{}, upload(multi.Bytes(), "m.xlsx")).AssertOK().AssertSee("One,Two")

	// a broken file is an error response
	client.Upload("/api/import", url.Values{}, upload([]byte("PK not really"), "bad.xlsx")).AssertInternalServerError()
	// no file at all
	client.Upload("/api/import", url.Values{"x": {"1"}}).AssertStatus(422)
}

func TestUploadFormat(t *testing.T) {
	if fastexcel.UploadFormat(nil) != fastexcel.FormatUnknown {
		t.Fatal("nil upload")
	}
}

func TestReexportedHelpers(t *testing.T) {
	if fastexcel.ColumnLetters(28) != "AB" {
		t.Error("ColumnLetters")
	}
	if n, err := fastexcel.ColumnIndex("AB"); err != nil || n != 28 {
		t.Error("ColumnIndex")
	}
	if _, err := fastexcel.ColumnIndex(0); !errors.Is(err, fastexcel.ErrInvalidColumn) {
		t.Error("ErrInvalidColumn")
	}
	if fastexcel.FormatFromName("x.ods") != fastexcel.FormatODS {
		t.Error("FormatFromName")
	}
	r := fastexcel.NewRow("a", 1)
	if r.String("a") != "1" || fastexcel.ListRow(1).Len() != 1 {
		t.Error("rows")
	}
	src := fastexcel.MapSlice(users, func(u user) (fastexcel.Row, bool) { return fastexcel.NewRow("n", u.Name), u.ID > 1 })
	if rows, _ := fastexcel.Collect(src); len(rows) != 2 {
		t.Error("MapSlice")
	}
	if rows, _ := fastexcel.Collect(fastexcel.FromSlice(users)); len(rows) != 3 {
		t.Error("FromSlice")
	}
	if rows, _ := fastexcel.Collect(fastexcel.Rows([]map[string]any{{"a": 1}})); len(rows) != 1 {
		t.Error("Rows")
	}
	if _, err := fastexcel.ToRow(users[0]); err != nil {
		t.Error("ToRow")
	}
	if c := fastexcel.StyledCell("x", fastexcel.Style{Bold: true}); c.Style == nil {
		t.Error("StyledCell")
	}
	if c := fastexcel.FormulaCell("A1"); c.Formula != "A1" {
		t.Error("FormulaCell")
	}
	seq := func(yield func(user) bool) { yield(users[0]) }
	if rows, _ := fastexcel.Collect(fastexcel.FromSeq(iter.Seq[user](seq))); len(rows) != 1 {
		t.Error("FromSeq")
	}
	if rows, _ := fastexcel.Collect(fastexcel.MapSeq(iter.Seq[user](seq), func(u user) (fastexcel.Row, bool) { return fastexcel.NewRow("a", 1), true })); len(rows) != 1 {
		t.Error("MapSeq")
	}
	seq2 := func(yield func(user, error) bool) { yield(users[0], nil) }
	if rows, _ := fastexcel.Collect(fastexcel.MapSeq2(iter.Seq2[user, error](seq2), func(u user) (fastexcel.Row, bool) { return fastexcel.NewRow("a", 1), true })); len(rows) != 1 {
		t.Error("MapSeq2")
	}
}
