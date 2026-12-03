package disposableemail_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schedule"

	core "github.com/ozkanozcan/ozsuite-go/disposableemail"
	de "github.com/ozkanozcan/ozsuite-go/laravelgo/disposableemail"
)

func TestDefaultsUseTheBundledList(t *testing.T) {
	client, path := app(t, nil)
	c := de.From(client.Context())
	if !c.IsDisposable("example@yopmail.com") || c.IsDisposable("example@gmail.com") {
		t.Error("bundled list")
	}
	if c.IncludesSubdomains() {
		t.Error("subdomains are off by default")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("registering must not write the storage file")
	}
}

func TestEnvironmentSettings(t *testing.T) {
	client, _ := app(t, map[string]string{
		"DISPOSABLE_EMAIL_WHITELIST":          "yopmail.com, other.example",
		"DISPOSABLE_EMAIL_BLACKLIST":          "Mine.example",
		"DISPOSABLE_EMAIL_INCLUDE_SUBDOMAINS": "true",
	})
	c := de.From(client.Context())
	if c.IsDisposable("a@yopmail.com") || c.IsDisposable("a@sub.yopmail.com") {
		t.Error("whitelisted domain")
	}
	if !c.IsDisposable("a@mine.example") || !c.IsDisposable("a@x.mailinator.com") {
		t.Error("blacklist and subdomains")
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client, _ := app(t, map[string]string{"DISPOSABLE_EMAIL_WHITELIST": "yopmail.com"},
		func(c *de.Config) { c.Whitelist = nil; c.Blacklist = []string{"x.example"} })
	c := de.From(client.Context())
	if !c.IsDisposable("a@yopmail.com") || !c.IsDisposable("a@x.example") {
		t.Error("configure functions run after the environment is read")
	}
}

func TestRegisterFailsOnBadSettings(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"ttl":     {"DISPOSABLE_EMAIL_CACHE_TTL": "0"},
		"timeout": {"DISPOSABLE_EMAIL_TIMEOUT": "0"},
		"refresh": {"DISPOSABLE_EMAIL_REFRESH": "-1"},
		"storage": {"DISPOSABLE_EMAIL_STORAGE": ""},
	} {
		t.Run(name, func(t *testing.T) {
			if _, set := vars["DISPOSABLE_EMAIL_STORAGE"]; !set {
				vars["DISPOSABLE_EMAIL_STORAGE"] = t.TempDir() + "/d.json"
			}
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{de.New()},
				Env:      config.NewEnv(vars),
			})
			if name == "storage" {
				// An empty value counts as unset, so the default path applies.
				if err != nil {
					t.Fatalf("an empty storage setting should fall back to the default: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "DISPOSABLE_EMAIL_") {
				t.Errorf("error = %v", err)
			}
		})
	}
}

func TestRegisterFailsOnACorruptStoredList(t *testing.T) {
	path := t.TempDir() + "/d.json"
	if err := os.WriteFile(path, []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{de.New()},
		Env:      config.NewEnv(map[string]string{"DISPOSABLE_EMAIL_STORAGE": path}),
	})
	if !errors.Is(err, de.ErrInvalidSource) || !strings.Contains(err.Error(), path) {
		t.Errorf("error = %v", err)
	}
}

func TestAStoredListIsUsedInsteadOfTheBundledOne(t *testing.T) {
	path := t.TempDir() + "/d.json"
	if err := core.SaveFile(path, []string{"foo.example"}); err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{de.New()}},
		laraveltest.Env(map[string]string{"DISPOSABLE_EMAIL_STORAGE": path}))
	c := de.From(client.Context())
	if !c.IsDisposable("a@foo.example") || c.IsDisposable("a@yopmail.com") {
		t.Error("storage must win over the bundled list")
	}
}

func TestFromPanicsWithoutThePackage(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("From must panic without the application")
		}
	}()
	de.From(context.Background())
}

func TestUpdateCommand(t *testing.T) {
	one := newSource(t, 200, `["Foo.example","bar.example"]`)
	two := newSource(t, 200, `["local_test_source.org"]`)
	client, path := app(t, map[string]string{"DISPOSABLE_EMAIL_SOURCES": one.URL + "," + two.URL})

	client.Command("disposable:update").
		AssertSuccessful().
		AssertErrorOutputContains("updated successfully").
		AssertErrorOutputContains("3 domains")

	stored, err := core.LoadFile(path)
	if err != nil || !slices.Equal(stored, []string{"bar.example", "foo.example", "local_test_source.org"}) {
		t.Fatalf("stored = %v, %v", stored, err)
	}
	c := de.From(client.Context())
	if !c.IsDisposable("a@foo.example") || !c.IsDisposable("a@local_test_source.org") {
		t.Error("the running checker must use the new list")
	}
	if c.IsDisposable("a@yopmail.com") {
		t.Error("the update replaces the bundled list")
	}
	if one.hits.Load() != 1 || two.hits.Load() != 1 {
		t.Errorf("hits = %d, %d", one.hits.Load(), two.hits.Load())
	}
}

func TestUpdateCommandKeepsTheListWhenASourceFails(t *testing.T) {
	good := newSource(t, 200, `["new.example"]`)
	bad := newSource(t, 500, ``)
	path := t.TempDir() + "/d.json"
	if err := core.SaveFile(path, []string{"foo.example"}); err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{de.New()}},
		laraveltest.Env(map[string]string{
			"DISPOSABLE_EMAIL_STORAGE": path, "DISPOSABLE_EMAIL_SOURCES": good.URL + "," + bad.URL,
		}))

	client.Command("disposable:update").AssertFailed().AssertErrorOutputContains("500")

	stored, _ := core.LoadFile(path)
	if !slices.Equal(stored, []string{"foo.example"}) {
		t.Errorf("a failed update must not touch the stored list: %v", stored)
	}
	if !de.From(client.Context()).IsDisposable("a@foo.example") {
		t.Error("the running checker must keep the old list")
	}
}

func TestUpdateCommandRejectsBadSources(t *testing.T) {
	html := newSource(t, 200, `<html></html>`)
	empty := newSource(t, 200, `[]`)
	for name, src := range map[string]string{"html": html.URL, "empty": empty.URL, "scheme": "ftp://x.example/list"} {
		t.Run(name, func(t *testing.T) {
			client, path := app(t, map[string]string{"DISPOSABLE_EMAIL_SOURCES": src})
			client.Command("disposable:update").AssertFailed()
			if _, err := os.Stat(path); err == nil {
				t.Error("nothing may be stored")
			}
		})
	}
}

func TestUpdateCommandStorageFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only folder does not stop root")
	}
	src := newSource(t, 200, `["a.example"]`)
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	client, _ := app(t, map[string]string{
		"DISPOSABLE_EMAIL_SOURCES": src.URL,
		"DISPOSABLE_EMAIL_STORAGE": dir + "/d.json",
	})
	client.Command("disposable:update").AssertFailed().AssertErrorOutputContains("could not write to storage")
	if !de.From(client.Context()).IsDisposable("a@yopmail.com") {
		t.Error("the running list must be kept")
	}
}

func TestCustomFetcher(t *testing.T) {
	client, path := app(t, map[string]string{"DISPOSABLE_EMAIL_SOURCES": "bar"},
		func(c *de.Config) {
			c.Fetcher = de.FetcherFunc(func(_ context.Context, s string) ([]string, error) { return []string{s}, nil })
		})
	client.Command("disposable:update").AssertSuccessful()
	stored, _ := core.LoadFile(path)
	if !slices.Equal(stored, []string{"bar"}) {
		t.Errorf("stored = %v", stored)
	}
}

func TestUpdateIsFilledIntoTheCache(t *testing.T) {
	src := newSource(t, 200, `["cached.example"]`)
	client, _ := app(t, map[string]string{"DISPOSABLE_EMAIL_SOURCES": src.URL})
	client.Command("disposable:update").AssertSuccessful()
	ctx := client.Context()
	_ = de.From(ctx) // keep the checker warm

	list, ok, err := cache.Get[[]string](ctx, "disposable_email:domains")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || !slices.Equal(list, []string{"cached.example"}) {
		t.Errorf("cached list = %v", list)
	}
}

// With refresh 0 every call looks for a list another process published, as the
// disposable:update command does from the command line.
func TestARunningProcessPicksUpAnotherProcessesUpdate(t *testing.T) {
	for name, cacheOn := range map[string]string{"cache": "true", "no cache": "false"} {
		t.Run(name, func(t *testing.T) {
			client, path := app(t, map[string]string{"DISPOSABLE_EMAIL_REFRESH": "0", "DISPOSABLE_EMAIL_CACHE": cacheOn})
			ctx := client.Context()
			if !de.From(ctx).IsDisposable("a@yopmail.com") {
				t.Fatal("bundled list")
			}
			// Another process writes the stored list.
			time.Sleep(10 * time.Millisecond)
			if err := core.SaveFile(path, []string{"fresh.example"}); err != nil {
				t.Fatal(err)
			}
			if cacheOn == "true" {
				// The command also drops the cached copy.
				_ = cache.Forget(ctx, "disposable_email:domains:version")
				_ = cache.Forget(ctx, "disposable_email:domains")
			}
			c := de.From(ctx)
			if !c.IsDisposable("a@fresh.example") || c.IsDisposable("a@yopmail.com") {
				t.Error("the new list must be picked up")
			}
			// Unchanged: the same checker is reused.
			if de.From(ctx) != c {
				t.Error("an unchanged list must not be rebuilt")
			}
		})
	}
}

func TestTheCachedListIsUsedAndRepublished(t *testing.T) {
	client, _ := app(t, map[string]string{"DISPOSABLE_EMAIL_REFRESH": "0"})
	ctx := client.Context()
	_ = de.From(ctx) // first refresh publishes the bundled list
	if err := cache.Put(ctx, "disposable_email:domains", []string{"shared.example"}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := cache.Put(ctx, "disposable_email:domains:version", "v-other", time.Hour); err != nil {
		t.Fatal(err)
	}
	c := de.From(ctx)
	if !c.IsDisposable("a@shared.example") || c.IsDisposable("a@yopmail.com") {
		t.Error("a list published to the cache by another process must be used")
	}
}

func TestFlush(t *testing.T) {
	path := t.TempDir() + "/d.json"
	if err := core.SaveFile(path, []string{"foo.example"}); err != nil {
		t.Fatal(err)
	}
	pkg := de.New()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}},
		laraveltest.Env(map[string]string{"DISPOSABLE_EMAIL_STORAGE": path}))
	if !de.From(client.Context()).IsDisposable("a@foo.example") {
		t.Fatal("stored list")
	}
	if err := pkg.Flush(client.Context()); err != nil {
		t.Fatal(err)
	}
	c := de.From(client.Context())
	if c.IsDisposable("a@foo.example") || !c.IsDisposable("a@yopmail.com") {
		t.Error("flush must bring the bundled list back")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the stored file must be gone")
	}
}

func TestUpdateBeforeRegister(t *testing.T) {
	pkg := de.New()
	if _, err := pkg.Update(context.Background()); !errors.Is(err, de.ErrNotRegistered) {
		t.Errorf("Update = %v", err)
	}
	if err := pkg.Flush(context.Background()); !errors.Is(err, de.ErrNotRegistered) {
		t.Errorf("Flush = %v", err)
	}
	if pkg.Checker(context.Background()).IsDisposable("a@yopmail.com") {
		t.Error("an unregistered package has an empty checker")
	}
}

func TestMXResolverSetting(t *testing.T) {
	client, _ := app(t, nil, func(c *de.Config) {
		c.MXResolver = func(context.Context, string) ([]string, error) { return []string{"mail.mailinator.com"}, nil }
	})
	c := de.From(client.Context())
	if c.Check(client.Context(), "u@front.example", false) || !c.Check(client.Context(), "u@front.example", true) {
		t.Error("MX resolver")
	}
}

func scheduled(t *testing.T, vars map[string]string) *laraveltest.CommandResult {
	t.Helper()
	client, _ := app(t, vars)
	return client.Command("schedule:list").AssertSuccessful()
}

func TestSchedulerHook(t *testing.T) {
	scheduled(t, nil).AssertOutputMissing("disposable:update")
	scheduled(t, map[string]string{"DISPOSABLE_EMAIL_UPDATE_SCHEDULE": "daily"}).
		AssertOutputContains("disposable:update").AssertOutputContains("0 0 * * *")
	scheduled(t, map[string]string{"DISPOSABLE_EMAIL_UPDATE_SCHEDULE": "30 3 * * 1"}).
		AssertOutputContains("30 3 * * 1")
}

func TestScheduleUpdateFrequencies(t *testing.T) {
	for frequency, want := range map[string]string{
		"hourly":       "0 * * * *",
		" Daily ":      "0 0 * * *",
		"weekly":       "0 0 * * 0",
		"monthly":      "0 0 1 * *",
		"15 4 * * *":   "15 4 * * *",
		"*/10 * * * *": "*/10 * * * *",
	} {
		s := schedule.New(schedule.Config{})
		if _, err := de.ScheduleUpdate(s, frequency); err != nil {
			t.Fatal(err)
		}
		tasks := s.Tasks()
		if len(tasks) != 1 || tasks[0].Command != "disposable:update" || tasks[0].Expression != want {
			t.Errorf("%q = %+v, want %s", frequency, tasks, want)
		}
	}
	if _, err := de.ScheduleUpdate(schedule.New(schedule.Config{}), " "); err == nil {
		t.Error("an empty frequency must fail")
	}
	s := schedule.New(schedule.Config{})
	_, _ = de.ScheduleUpdate(s, "not a cron")
	if err := s.Check(); err == nil {
		t.Error("a bad cron expression must fail the schedule check")
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	pkg := de.New()
	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}},
			laraveltest.Env(map[string]string{"DISPOSABLE_EMAIL_STORAGE": t.TempDir() + "/d.json", "DISPOSABLE_EMAIL_WHITELIST": "yopmail.com"}))
		if de.From(client.Context()).IsDisposable("a@yopmail.com") {
			t.Fatal("wrong checker after Register")
		}
	}
}

func TestStoredFileIsAJSONArray(t *testing.T) {
	src := newSource(t, 200, `["b.example","a.example"]`)
	client, path := app(t, map[string]string{"DISPOSABLE_EMAIL_SOURCES": src.URL})
	client.Command("disposable:update").AssertSuccessful()
	raw, _ := os.ReadFile(path)
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil || !slices.Equal(list, []string{"a.example", "b.example"}) {
		t.Errorf("stored file = %s (%v)", raw, err)
	}
}
