package disposableemail_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	de "github.com/ozkanozcan/ozsuite-go/disposableemail"
)

func defaultChecker(t *testing.T, opts ...de.Option) *de.Checker {
	t.Helper()
	c, err := de.NewDefault(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEmbeddedList(t *testing.T) {
	list, err := de.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) < 50000 {
		t.Fatalf("embedded list has %d domains", len(list))
	}
	if !slices.IsSorted(list) {
		t.Error("embedded list is not sorted")
	}
	for _, want := range []string{"yopmail.com", "mailinator.com", "mail.mailinator.com"} {
		if _, ok := slices.BinarySearch(list, want); !ok {
			t.Errorf("embedded list lacks %s", want)
		}
	}
	// A caller changing the result must not corrupt later calls.
	list[0] = "changed.example"
	again, _ := de.Embedded()
	if again[0] == "changed.example" {
		t.Error("Embedded returned shared storage")
	}
}

func TestVerifyDisposability(t *testing.T) {
	c := defaultChecker(t)
	if !c.IsDisposable("example@yopmail.com") || c.IsNotDisposable("example@yopmail.com") || c.IsIndisposable("example@yopmail.com") {
		t.Error("yopmail.com should be disposable")
	}
	if c.IsDisposable("example@gmail.com") || !c.IsNotDisposable("example@gmail.com") || !c.IsIndisposable("example@gmail.com") {
		t.Error("gmail.com should not be disposable")
	}
}

func TestChecksTheFullEmailDomain(t *testing.T) {
	c := defaultChecker(t)
	if !c.IsDisposable("example@mailinator.com") {
		t.Error("mailinator.com")
	}
	if !c.IsDisposable("example@mail.mailinator.com") {
		t.Error("mail.mailinator.com is listed on its own")
	}
	if c.IsNotDisposable("example@isnotdisposable.mailinator.com") {
		return
	}
	t.Error("isnotdisposable.mailinator.com is not listed")
}

func TestSubdomains(t *testing.T) {
	off := defaultChecker(t, de.WithIncludeSubdomains(false))
	if off.IsDisposable("example@subdomain.mailinator.com") {
		t.Error("subdomains must not match by default")
	}
	on := defaultChecker(t, de.WithIncludeSubdomains(true))
	if !on.IncludesSubdomains() {
		t.Error("IncludesSubdomains")
	}
	for email, want := range map[string]bool{
		"example@subdomain.mailinator.com":      true,
		"example@a.b.c.mailinator.com":          true,
		"example@mailinator.com":                true,
		"example@subdomainmailinator.com":       false, // not on a label boundary
		"example@com":                           false,
		"example@gmail.com":                     false,
		"example@mail.subdomain.mailinator.com": true,
	} {
		if got := on.IsDisposable(email); got != want {
			t.Errorf("%s = %v, want %v", email, got, want)
		}
	}
}

func TestEmailParsing(t *testing.T) {
	c := de.New([]string{"Bad.Example"})
	for email, want := range map[string]bool{
		"x@bad.example":        true,
		"x@BAD.EXAMPLE":        true,
		"x@bad.example.":       true, // trailing root dot
		"x@ bad.example ":      true,
		"a@b@bad.example":      false, // the text after the first @ is "b@bad.example"
		"bad.example":          false, // no @
		"x@":                   false,
		"":                     false,
		"@bad.example":         true,
		"user@sub.bad.example": false,
	} {
		if got := c.IsDisposable(email); got != want {
			t.Errorf("%q = %v, want %v", email, got, want)
		}
	}
}

func TestWhitelist(t *testing.T) {
	c := defaultChecker(t, de.WithWhitelist("YopMail.com", "  ", "@mailinator.com"), de.WithIncludeSubdomains(true))
	if c.Contains("yopmail.com") || c.Contains("mailinator.com") {
		t.Error("whitelisted domains must leave the list")
	}
	if c.IsDisposable("example@yopmail.com") || c.IsDisposable("example@subdomain.yopmail.com") {
		t.Error("whitelisted domain and its subdomains are allowed once the root is removed")
	}
	if !c.IsDisposable("example@guerrillamail.com") {
		t.Error("other domains stay disposable")
	}
}

func TestWhitelistedSubdomainOverridesAListedParent(t *testing.T) {
	c := de.New([]string{"spam.example"}, de.WithWhitelist("mail.spam.example"), de.WithIncludeSubdomains(true))
	if c.IsDisposable("a@mail.spam.example") {
		t.Error("an explicitly allowed subdomain must pass")
	}
	if !c.IsDisposable("a@other.spam.example") || !c.IsDisposable("a@spam.example") {
		t.Error("the rest of the parent stays disposable")
	}
}

func TestBlacklist(t *testing.T) {
	c := de.New([]string{"a.example"}, de.WithBlacklist("Mine.Example", "a.example"), de.WithWhitelist("white.example"))
	if !c.IsDisposable("x@mine.example") || !c.IsDisposable("x@a.example") {
		t.Error("blacklisted domains are disposable")
	}
	c2 := de.New(nil, de.WithBlacklist("white.example"), de.WithWhitelist("white.example"))
	if c2.IsDisposable("x@white.example") {
		t.Error("the whitelist wins over the blacklist")
	}
	if c.Len() != 2 || !slices.Equal(c.Domains(), []string{"a.example", "mine.example"}) {
		t.Errorf("domains = %v", c.Domains())
	}
}

func TestMXInspection(t *testing.T) {
	var calls atomic.Int32
	resolver := func(_ context.Context, domain string) ([]string, error) {
		calls.Add(1)
		switch domain {
		case "front-domain.example":
			return []string{"Mail.Mailinator.com."}, nil
		case "broken.example":
			return nil, errors.New("dns down")
		default:
			return []string{"gmail-smtp-in.l.google.com"}, nil
		}
	}
	c := defaultChecker(t, de.WithMXResolver(resolver))
	ctx := context.Background()

	if c.Check(ctx, "user@front-domain.example", false) {
		t.Error("without MX the front domain passes")
	}
	if calls.Load() != 0 {
		t.Error("no lookup without checkMX")
	}
	if !c.Check(ctx, "user@front-domain.example", true) {
		t.Error("MX points at a listed domain")
	}
	if c.Check(ctx, "user@legitimate-company.example", true) {
		t.Error("legitimate MX host")
	}
	// Subdomains of listed MX targets match whatever the subdomain setting is.
	sub := de.New([]string{"mailinator.com"}, de.WithMXResolver(func(context.Context, string) ([]string, error) {
		return []string{"in.eu.mailinator.com"}, nil
	}))
	if !sub.Check(ctx, "u@x.example", true) {
		t.Error("MX target subdomain must match on a label boundary")
	}
	// Lookup errors count as no hosts and are not memoized.
	if c.Check(ctx, "u@broken.example", true) {
		t.Error("lookup error must not mark disposable")
	}
	before := calls.Load()
	c.Check(ctx, "u@broken.example", true)
	if calls.Load() != before+1 {
		t.Error("a failed lookup must be retried")
	}
	// Successful lookups are memoized.
	before = calls.Load()
	c.Check(ctx, "user@front-domain.example", true)
	c.Check(ctx, "user@legitimate-company.example", true)
	if calls.Load() != before {
		t.Error("MX lookups must be memoized")
	}
	if c.Check(ctx, "nodomain", true) {
		t.Error("no domain")
	}
}

func TestConcurrentUse(t *testing.T) {
	c := de.New([]string{"bad.example"}, de.WithMXResolver(func(context.Context, string) ([]string, error) {
		return []string{"mx.bad.example"}, nil
	}))
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				c.Check(context.Background(), "x@front.example", true)
				c.IsDisposable("x@bad.example")
			}
		}()
	}
	wg.Wait()
}

func TestNormalizeAndParse(t *testing.T) {
	got := de.NormalizeDomains([]string{"B.com", " a.com ", "b.com", "", "@c.com", "d.com."})
	if !slices.Equal(got, []string{"a.com", "b.com", "c.com", "d.com"}) {
		t.Errorf("normalized = %v", got)
	}
	if _, err := de.ParseDomains([]byte(`{"a":1}`)); !errors.Is(err, de.ErrInvalidSource) {
		t.Errorf("object error = %v", err)
	}
	if _, err := de.ParseDomains([]byte(`[1,2]`)); !errors.Is(err, de.ErrInvalidSource) {
		t.Errorf("numbers error = %v", err)
	}
	if de.DomainOf("a@B.com") != "b.com" || de.DomainOf("none") != "" {
		t.Error("DomainOf")
	}
}
