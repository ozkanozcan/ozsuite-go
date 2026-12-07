package purifier

import "testing"

// The sanitizer rewrites some hrefs (it percent-encodes backslashes) and drops
// others, so the browser-side classification is tested on its own as well,
// with the hrefs a browser could be handed.
func TestIsExternalFollowsTheBrowserUrlParser(t *testing.T) {
	rules := newRelRules(Standard().ExternalLinkRel("noopener").InternalHosts("example.com", "www.example.com", "Bücher.example"))

	internal := []string{
		"", " ", "/a", "a/b", "../x", "./x", "?q", "#çapa", "#", "1http://evil.test", "x y/z",
		"mailto:a@evil.test", "MAILTO:a@evil.test", "tel:+90", "ma\til\nto:a@b", "\x01 mailto:a@b",
		"https://example.com", "https://example.com/x?y#z", "HTTP://WWW.EXAMPLE.COM/", "ftp://example.com/f",
		"ws://example.com/", "wss://example.com:443/",
		"//example.com/x", "//EXAMPLE.com", `\\example.com/x`, `/\example.com/x`, `\/example.com/x`, "///example.com/x",
		`https:\\example.com/x`, `https:/\example.com`, `https:\/example.com`, "https:///example.com", `https:\\\example.com`,
		"htt\tps://example.com/x", "https://exam\nple.com", "https:\r\n//example.com", "\t https://example.com/ \n",
		"https://example.com:8443/", "https://example.com:/", "https://example.com:0080/", "https://example.com:65535/",
		"https://user@example.com/", "https://user:pw@example.com/", "https://a@b@example.com/", "https://:@example.com/",
		"https://example.com./", "https://example.com.../", "https://example%2Ecom/", "https://%65xample.com/",
		`https://example.com\@evil.test/`, `https://example.com\evil.test/`, "https://example.com#@evil.test",
		"https://example.com?@evil.test", "https://example.com/@evil.test", "https://example.com:80/@evil.test",
		"https://bücher.example/", "https://b%C3%BCcher.example/",
	}
	for _, href := range internal {
		if rules.isExternal(href) {
			t.Errorf("%q: classified external, want internal", href)
		}
	}

	external := []string{
		"https://evil.test", "//evil.test", `\\evil.test`, `/\evil.test`, `https:\\evil.test`, "///evil.test",
		"https://example.com.evil.test/", "https://evil.test/example.com", "https://sub.example.com/",
		"https://example.com@evil.test/", "https://example.com:80@evil.test/", "https://example.com%40evil.test/",
		"https://user@evil.test@example.com@evil.test/", "https://example.com%2f@evil.test/",
		"https://example.com:99999/", "https://example.com:65536/", "https://example.com:80x/", "https://example.com:-1/",
		"https://example.com:123456789/", "https://[::1]/", "https://[example.com]/", "https://127.0.0.1/", "https://0x7f.1/",
		"https:///", "https://", "https://@/", "https://:80/", "https://%/", "https://exa mple.com/", "https://example.com%00/",
		"https://example%2Fcom/", "https://example.com%25/", "https://%ff.example/", "https://BÜCHER.example/",
		"https://exämple.com/", "https://exa\x00mple.com/", "https://example.com<.test/",
		// Without two slashes the meaning depends on the page: not certain.
		"https:example.com", "https:/example.com", "http:example.com", "https:", "https:?x", "https:#x", "HTTPS:example.com",
		"data:text/plain,hi", "data://example.com/", "javascript:alert(1)", "view-source:https://example.com",
		"file://example.com/x", "custom://example.com/", "git+ssh://example.com/x", "blob:https://example.com/uuid",
		"mailto://example.com/", "tel://example.com", "mailto://evil.test/",
		"//a.invalid/x", "//b.invalid/x", "https://a.invalid/", "//[::1]/", "//", "///", `\\`,
	}
	for _, href := range external {
		if !rules.isExternal(href) {
			t.Errorf("%q: classified internal, want external", href)
		}
	}
}

func TestNormalizeHostEntries(t *testing.T) {
	got := normalizeHostEntries([]string{
		"Example.COM", "example.com", "https://WWW.Example.com:8443/path?q#f", "//cdn.example.com", "example.org.", " a.test ",
		"user@b.test", "", "  ", "[::1]", "bad host", "x%zz.test", "a.test:8080", "c.test:99999", "b%C3%BCcher.example",
	})
	want := []string{"a.test", "bücher.example", "cdn.example.com", "example.com", "example.org", "b.test", "www.example.com"}

	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	seen := map[string]bool{}
	for _, host := range got {
		seen[host] = true
	}
	for _, host := range want {
		if !seen[host] {
			t.Errorf("missing %q in %q", host, got)
		}
	}
}

func TestRelTokens(t *testing.T) {
	for in, want := range map[string]string{
		"":                    "",
		"  ":                  "",
		"NoFollow  UGC":       "nofollow ugc",
		"\tnofollow\n\r\fugc": "nofollow ugc",
		"a b":                 "a b",
		"booKmark":            "booKmark",
		"nofollow,ugc":        "nofollow,ugc",
	} {
		got := ""
		for i, token := range relTokens(in) {
			if i > 0 {
				got += " "
			}
			got += token
		}
		if got != want {
			t.Errorf("relTokens(%q) = %q, want %q", in, got, want)
		}
	}
}
