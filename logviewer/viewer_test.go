package logviewer

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (*Viewer, string) {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "laravel-2026-12-02.log"), "[2026-12-02 10:00:00] local.INFO: old\n")
	write(t, filepath.Join(dir, "laravel-2026-12-03.log"), "[2026-12-03 10:00:00] local.ERROR: first\ntrace 1\n[2026-12-03 10:00:01] local.INFO: second\n")
	write(t, filepath.Join(dir, "worker", "jobs.LOG"), "[2026-12-03 11:00:00] local.INFO: job\n")
	write(t, filepath.Join(dir, "notes.txt"), "not a log")
	v, err := New(Config{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}

	return v, dir
}

func TestFilesFoldersTree(t *testing.T) {
	v, _ := fixture(t)
	files, err := v.Files()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	want := "worker/jobs.LOG laravel-2026-12-03.log laravel-2026-12-02.log"
	if strings.Join(paths, " ") != want {
		t.Errorf("files = %v, want %s", paths, want)
	}
	if files[0].Folder != "worker" || files[0].Name != "jobs.LOG" || files[1].Folder != "" || files[1].Size == 0 {
		t.Errorf("files[0..1] = %+v %+v", files[0], files[1])
	}

	folders, _ := v.Folders()
	if len(folders) != 1 || folders[0] != "worker" {
		t.Errorf("folders = %v", folders)
	}
	sub, err := v.FolderFiles("worker")
	if err != nil || len(sub) != 1 {
		t.Errorf("folder files = %v, %v", sub, err)
	}
	if _, err := v.FolderFiles("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing folder: %v", err)
	}
	if _, err := v.FolderFiles("../x"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("bad folder: %v", err)
	}

	tree, err := v.Tree()
	if err != nil || len(tree.Files) != 2 || len(tree.Folders) != 1 || tree.Folders[0].Name != "worker" || len(tree.Folders[0].Files) != 1 {
		t.Errorf("tree = %+v, %v", tree, err)
	}
}

func TestMissingDirHasNoFiles(t *testing.T) {
	v, err := New(Config{Dir: filepath.Join(t.TempDir(), "nope")})
	if err != nil {
		t.Fatal(err)
	}
	if files, err := v.Files(); err != nil || len(files) != 0 {
		t.Errorf("files = %v, %v", files, err)
	}
	if folders, err := v.Folders(); err != nil || len(folders) != 0 {
		t.Errorf("folders = %v, %v", folders, err)
	}
}

func TestPatterns(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.log"), "x")
	write(t, filepath.Join(dir, "b.txt"), "x")
	v, err := New(Config{Dir: dir, Pattern: "*.txt, *.LOG"})
	if err != nil {
		t.Fatal(err)
	}
	if files, _ := v.Files(); len(files) != 2 {
		t.Errorf("files = %v", files)
	}
	for _, cfg := range []Config{{}, {Dir: dir, Pattern: "[a"}, {Dir: dir, Pattern: " , "}} {
		if _, err := New(cfg); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("New(%+v) = %v", cfg, err)
		}
	}
}

func TestReadNewestFirstAndLimits(t *testing.T) {
	v, dir := fixture(t)
	log, err := v.Read("laravel-2026-12-03.log")
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Entries) != 2 || log.Entries[0].Message != "second" || log.Entries[1].Stack != "trace 1" || log.Plain || log.File.Size == 0 {
		t.Errorf("log = %+v", log)
	}
	if l, err := v.Read("worker/jobs.LOG"); err != nil || l.File.Folder != "worker" || len(l.Entries) != 1 {
		t.Errorf("sub = %+v, %v", l, err)
	}

	write(t, filepath.Join(dir, "plain.log"), "line one\nline two\n")
	if l, err := v.Read("plain.log"); err != nil || !l.Plain || len(l.Entries) != 2 || l.Entries[0].Message != "line two" {
		t.Errorf("plain = %+v, %v", l, err)
	}

	small, _ := New(Config{Dir: dir, MaxFileSize: 10})
	l, err := small.Read("laravel-2026-12-03.log")
	if !errors.Is(err, ErrFileTooLarge) || l == nil || l.File.Name != "laravel-2026-12-03.log" || len(l.Entries) != 0 {
		t.Errorf("too large = %+v, %v", l, err)
	}
	unlimited, _ := New(Config{Dir: dir, MaxFileSize: -1})
	if _, err := unlimited.Read("laravel-2026-12-03.log"); err != nil || unlimited.MaxFileSize() >= 0 {
		t.Errorf("unlimited: %v", err)
	}
	if v.MaxFileSize() != DefaultMaxFileSize || v.Dir() != dir && !strings.HasSuffix(v.Dir(), filepath.Base(dir)) {
		t.Errorf("max %d dir %s", v.MaxFileSize(), v.Dir())
	}
}

func TestResolveRejectsEscapes(t *testing.T) {
	v, dir := fixture(t)
	outside := filepath.Join(filepath.Dir(dir), "outside-"+filepath.Base(dir)+".log")
	write(t, outside, "secret")
	t.Cleanup(func() { os.Remove(outside) })
	if err := os.Symlink(outside, filepath.Join(dir, "link.log")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if err := os.Symlink(filepath.Dir(dir), filepath.Join(dir, "up")); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]error{
		"":                             ErrInvalidPath,
		"../x.log":                     ErrInvalidPath,
		"a/../../x.log":                ErrInvalidPath,
		"/etc/passwd":                  ErrInvalidPath,
		"a\\b.log":                     ErrInvalidPath,
		"a\x00.log":                    ErrInvalidPath,
		"notes.txt":                    ErrNotFound, // wrong pattern
		"missing.log":                  ErrNotFound,
		"worker":                       ErrNotFound, // directory
		"link.log":                     ErrNotFound, // link out of the directory
		"up/" + filepath.Base(outside): ErrNotFound, // folder link out of the directory
	} {
		if _, err := v.Resolve(name); !errors.Is(err, want) {
			t.Errorf("Resolve(%q) = %v, want %v", name, err, want)
		}
		if _, err := v.Read(name); err == nil {
			t.Errorf("Read(%q) must fail", name)
		}
	}
	if p, err := v.Resolve("./laravel-2026-12-03.log"); err != nil || !strings.HasSuffix(p, "laravel-2026-12-03.log") {
		t.Errorf("resolve ok: %v %v", p, err)
	}
	// The link is neither listed nor deletable.
	if files, _ := v.Files(); len(files) != 3 {
		t.Errorf("files = %v", files)
	}
	if err := v.Delete("link.log"); err == nil {
		t.Error("delete through a link")
	}
	if b, _ := os.ReadFile(outside); string(b) != "secret" {
		t.Error("outside file touched")
	}
}

func TestCleanDelete(t *testing.T) {
	v, dir := fixture(t)
	if err := v.Clean("laravel-2026-12-03.log"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, "laravel-2026-12-03.log")); err != nil || info.Size() != 0 {
		t.Errorf("clean: %v %v", info, err)
	}
	if l, err := v.Read("laravel-2026-12-03.log"); err != nil || len(l.Entries) != 0 {
		t.Errorf("read cleaned: %+v %v", l, err)
	}
	if err := v.Delete("laravel-2026-12-02.log"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "laravel-2026-12-02.log")); !os.IsNotExist(err) {
		t.Error("not deleted")
	}
	if err := v.Delete("laravel-2026-12-02.log"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	if err := v.Clean("../x"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("clean: %v", err)
	}

	n, err := v.DeleteAll("worker")
	if err != nil || n != 1 {
		t.Errorf("delete worker = %d, %v", n, err)
	}
	n, err = v.DeleteAll("")
	if err != nil || n != 1 {
		t.Errorf("delete all = %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Error("non-log file must stay")
	}
	if n, err := v.DeleteAll(""); err != nil || n != 0 {
		t.Errorf("again = %d, %v", n, err)
	}
}

func TestSelect(t *testing.T) {
	var entries []Entry
	for i := 0; i < 25; i++ {
		level := "info"
		if i%5 == 0 {
			level = "error"
		}
		entries = append(entries, Entry{Level: level, Message: fmt.Sprintf("message %d", i), Stack: "trace-" + level})
	}
	r := Select(entries, Query{PerPage: 10})
	if r.Total != 25 || r.Pages != 3 || len(r.Entries) != 10 || r.Page != 1 || r.Counts["error"] != 5 || r.Counts["info"] != 20 {
		t.Errorf("r = %+v", r)
	}
	r = Select(entries, Query{PerPage: 10, Page: 99})
	if r.Page != 3 || len(r.Entries) != 5 || r.Entries[0].Message != "message 20" {
		t.Errorf("last page = %+v", r)
	}
	r = Select(entries, Query{Level: " ERROR "})
	if r.Total != 5 || r.PerPage != 50 || r.Counts["info"] != 20 {
		t.Errorf("level = %+v", r)
	}
	r = Select(entries, Query{Search: "TRACE-error"})
	if r.Total != 5 || r.Counts["info"] != 0 {
		t.Errorf("search = %+v", r)
	}
	r = Select(nil, Query{Page: -3})
	if r.Total != 0 || r.Pages != 1 || r.Page != 1 || len(r.Entries) != 0 {
		t.Errorf("empty = %+v", r)
	}
}

func TestRenderPage(t *testing.T) {
	v, _ := fixture(t)
	files, _ := v.Files()
	log, _ := v.Read("laravel-2026-12-03.log")
	cur := log.File
	q := Query{Search: "<b>x</b>", PerPage: 1}
	var buf bytes.Buffer
	err := RenderPage(&buf, Page{
		Title:    "Logs <script>",
		BasePath: "/log-viewer/",
		Files:    files, Current: &cur,
		Result: Select(log.Entries, q), Query: q,
		Notice: "Cleaned <b>", CSRFToken: "tok&en",
		AllowDownload: true, AllowClean: true, AllowDelete: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"<title>Logs &lt;script&gt;</title>",
		`href="/log-viewer/download?file=laravel-2026-12-03.log"`,
		`action="/log-viewer/clean"`, `action="/log-viewer/delete"`, `action="/log-viewer/delete-all"`,
		`name="_token" value="tok&amp;en"`,
		`href="/log-viewer?file=worker%2Fjobs.LOG"`,
		"Cleaned &lt;b&gt;",
		`value="&lt;b&gt;x&lt;/b&gt;"`,
		"No entries.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(out, "<script") || strings.Contains(out, "<b>x</b>") {
		t.Error("page must escape input")
	}

	// A page with entries, a stack, paging and no destructive buttons.
	q = Query{PerPage: 1}
	buf.Reset()
	err = RenderPage(&buf, Page{BasePath: "/lv", Files: files, Current: &cur, Result: Select(log.Entries, q), Query: q})
	if err != nil {
		t.Fatal(err)
	}
	out = buf.String()
	for _, want := range []string{"<title>Log viewer</title>", `class="badge info"`, "second", "Older", "1-1 of 2", "all 2", "error 1", `href="/lv?file=laravel-2026-12-03.log&amp;page=2"`} {
		if !strings.Contains(out, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(out, "Download") || strings.Contains(out, "Clean") || strings.Contains(out, "Delete") {
		t.Error("buttons must follow the Allow flags")
	}
	if strings.Contains(out, `href="/lv?file=laravel-2026-12-03.log&amp;level=error"`) == false {
		t.Error("level chip link")
	}

	// Too large, and the empty page with a hint.
	buf.Reset()
	if err := RenderPage(&buf, Page{BasePath: "/lv", Files: files, Current: &cur, TooLarge: true, MaxFileSize: 100, AllowDownload: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "is not shown") || !strings.Contains(buf.String(), "Download it") {
		t.Error("too large notice")
	}
	buf.Reset()
	if err := RenderPage(&buf, Page{BasePath: "/lv", Hint: "enable <daily>"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "enable &lt;daily&gt;") || !strings.Contains(buf.String(), "No log files") {
		t.Error("hint")
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB", 5 << 20: "5.0 MiB", 3 << 30: "3.0 GiB"} {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %s, want %s", n, got, want)
		}
	}
}
