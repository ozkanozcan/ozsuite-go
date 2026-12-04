package browserdetect_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/browserdetect"
)

const (
	windowsChrome = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	firefox       = "Mozilla/5.0 (Windows NT 6.1; WOW64; rv:40.0) Gecko/20100101 Firefox/40.1"
	oldIPad       = "Mozilla/5.0(iPad; U; CPU iPhone OS 3_2 like Mac OS X; en-us) AppleWebKit/531.21.10 (KHTML, like Gecko) Version/4.0.4 Mobile/7B314 Safari/531.21."
	ie9           = "Mozilla/5.0 (compatible; MSIE 9.0; Windows NT 6.1; Trident/5.0)"
)

func TestATabletThatAlsoLooksLikeAPhoneIsATablet(t *testing.T) {
	d := newParser(t).Parse(oldIPad)

	if !d.IsTablet || d.IsMobile || d.IsDesktop {
		t.Errorf("classes = mobile %v tablet %v desktop %v", d.IsMobile, d.IsTablet, d.IsDesktop)
	}
	if d.DeviceFamily != "Apple" || d.DeviceModel != "iPad" {
		t.Errorf("device = %q %q", d.DeviceFamily, d.DeviceModel)
	}
}

func TestExactlyOneDeviceClassIsTrue(t *testing.T) {
	parser := newParser(t)

	for _, agent := range []string{
		"", "NotGonaMatchMe", windowsChrome, oldIPad,
		"Mozilla/5.0 (Linux; Android 11; Pixel 5) AppleWebKit/537.36 Chrome/120.0 Mobile Safari/537.36",
	} {
		d := parser.Parse(agent)
		count := 0
		for _, class := range []bool{d.IsMobile, d.IsTablet, d.IsDesktop} {
			if class {
				count++
			}
		}
		if count != 1 {
			t.Errorf("%q: %d device classes", agent, count)
		}
	}
}

func TestAnUnknownAgentIsADesktopWithThePHPDefaults(t *testing.T) {
	d := newParser(t).Parse("NotGonaMatchMe")

	if !d.IsDesktop || d.DeviceType() != "Desktop" || d.UserAgent != "NotGonaMatchMe" {
		t.Errorf("unexpected: %+v", d)
	}
	if d.BrowserFamily != "Unknown" || d.BrowserName != "" || d.BrowserEngine != "Unknown" ||
		d.PlatformFamily != "Unknown" || d.DeviceModel != "" || d.BrowserVersionMajor != 0 {
		t.Errorf("defaults: %+v", d)
	}
}

func TestPrerenderIsABotOnDesktopAndOnMobile(t *testing.T) {
	parser := newParser(t)

	desktop := parser.Parse("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/W.X.Y.Z Safari/537.36 Prerender (+https://github.com/prerender/prerender)")
	if !desktop.IsBot || !desktop.IsDesktop || desktop.IsMobile || desktop.IsTablet {
		t.Errorf("desktop prerender: %+v", desktop)
	}

	mobile := parser.Parse("Mozilla/5.0 (Linux; Android 11; Pixel 5) AppleWebKit/537.36 (KHTML, like Gecko)Chrome/W.X.Y.Z Mobile Safari/537.36 Prerender (+https://github.com/prerender/prerender)")
	if !mobile.IsBot || !mobile.IsMobile || mobile.IsDesktop || mobile.IsTablet {
		t.Errorf("mobile prerender: %+v", mobile)
	}
}

func TestInAppRules(t *testing.T) {
	parser := newParser(t)

	for _, agent := range []string{
		"WebView",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 10_0_1 like Mac OS X) AppleWebKit/602.1.32 (KHTML, like Gecko) Mobile/14A403 Twitter for iPhone",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 10_1_1 like Mac OS X) AppleWebKit/602.2.14 (KHTML, like Gecko) Mobile/14B100 MicroMessenger/6.3.30 NetType/WIFI Language/en",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 9_3_5 like Mac OS X) AppleWebKit/601.1.46 (KHTML, like Gecko) Version/9.0 Mobile/13G36",
		"Mozilla/5.0 (Linux; Android 5.1.1; Nexus 5 Build/LMY48B; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/43.0.2357.65 Mobile Safari/537.36",
	} {
		if !parser.Parse(agent).IsInApp {
			t.Errorf("%q should be in-app", agent)
		}
	}

	for _, agent := range []string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Mobile/15E148 Safari/604.1",
		"Mozilla/5.0 (Linux; Android 11; Pixel 5) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
		windowsChrome,
	} {
		if parser.Parse(agent).IsInApp {
			t.Errorf("%q should not be in-app", agent)
		}
	}
}

func TestVersionsAreSplitAndReadable(t *testing.T) {
	parser := newParser(t)

	d := parser.Parse("Mozilla/5.0 (Windows NT 6.1) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/41.0.2228.0 Safari/537.36")
	if d.BrowserFamily != "Chrome" || d.BrowserVersionMajor != 41 || d.BrowserVersionMinor != 0 ||
		d.BrowserVersionPatch != 2228 || d.BrowserVersion != "41.0.2228" || d.BrowserName != "Chrome 41.0.2228" {
		t.Errorf("chrome: %+v", d)
	}

	f := parser.Parse(firefox)
	if f.BrowserVersion != "40.1" || f.BrowserName != "Firefox 40.1" || f.PlatformName != "Windows 7" {
		t.Errorf("firefox: %+v", f)
	}
}

func TestInternetExplorerVersionsCompare(t *testing.T) {
	parser := newParser(t)
	ie := parser.Parse(ie9)

	for _, tt := range []struct {
		version  int
		operator string
		want     bool
	}{
		{9, "=", true}, {9, "==", true}, {10, "<", true}, {8, ">=", true},
		{9, "<", false}, {9, "unknown-operator", false},
	} {
		if got := ie.IsIEVersion(tt.version, tt.operator); got != tt.want {
			t.Errorf("IsIEVersion(%d, %q) = %v", tt.version, tt.operator, got)
		}
	}

	if parser.Parse(windowsChrome).IsIEVersion(120, "=") {
		t.Error("only Internet Explorer answers")
	}
}

func TestVendorAndPlatformFlags(t *testing.T) {
	parser := newParser(t)

	tests := []struct {
		agent string
		check func(*browserdetect.Detection) bool
		name  string
	}{
		{windowsChrome, func(d *browserdetect.Detection) bool { return d.IsChrome && d.IsWindows }, "chrome windows"},
		{firefox, func(d *browserdetect.Detection) bool { return d.IsFirefox }, "firefox"},
		{"Opera/9.80 (Windows NT 6.0) Presto/2.12.388 Version/12.14", func(d *browserdetect.Detection) bool { return d.IsOpera }, "opera"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Version/17.1 Safari/605.1.15", func(d *browserdetect.Detection) bool { return d.IsSafari && d.IsMac }, "safari mac"},
		{windowsChrome + " Edg/120.0.0.0", func(d *browserdetect.Detection) bool { return d.IsEdge }, "edge"},
		{"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/51.0.2704.79 Safari/537.36 Edge/14.14931", func(d *browserdetect.Detection) bool { return d.IsEdge }, "legacy edge"},
		{"Mozilla/5.0 (Linux; Android 11; Pixel 5) Chrome/120.0.0.0 Mobile Safari/537.36", func(d *browserdetect.Detection) bool { return d.IsAndroid }, "android"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_2 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1", func(d *browserdetect.Detection) bool { return d.IsMac }, "ios"},
		{"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:109.0) Gecko/20100101 Firefox/118.0", func(d *browserdetect.Detection) bool { return d.IsLinux }, "ubuntu"},
		{"Mozilla/5.0 (X11; Fedora; Linux x86_64; rv:109.0) Gecko/20100101 Firefox/118.0", func(d *browserdetect.Detection) bool { return d.IsLinux }, "fedora"},
	}

	for _, tt := range tests {
		if !tt.check(parser.Parse(tt.agent)) {
			t.Errorf("%s: flags not set for %q", tt.name, tt.agent)
		}
	}
}

func TestBotsKeepADeviceClass(t *testing.T) {
	parser := newParser(t)

	google := parser.Parse("Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)")
	if !google.IsBot || google.DeviceType() != "Bot" {
		t.Errorf("googlebot: %+v", google)
	}

	mobile := parser.Parse("Mozilla/5.0 (Linux; Android 6.0.1; Nexus 5X Build/MMB29P) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/W.X.Y.Z Mobile Safari/537.36 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)")
	if !mobile.IsBot || !mobile.IsMobile || mobile.DeviceType() != "Mobile" {
		t.Errorf("mobile googlebot: %+v", mobile)
	}

	if parser.Parse(windowsChrome).IsBot {
		t.Error("a Chrome on Windows is not a bot")
	}
}

func TestEnginesAreNamedFromTokens(t *testing.T) {
	parser := newParser(t)

	for agent, want := range map[string]string{
		windowsChrome: "Blink",
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/20.0.1132.57 Safari/536.11":                                 "WebKit",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Version/17.1 Safari/605.1.15":                  "WebKit",
		"Mozilla/5.0 (Windows NT 10.0; rv:120.0) Gecko/20100101 Firefox/120.0":                                               "Gecko",
		"Mozilla/5.0 (Windows NT 6.1; WOW64; Trident/7.0; rv:11.0) like Gecko":                                               "Trident",
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/51.0 Safari/537.36 Edge/14.14931":                           "EdgeHTML",
		"Opera/9.80 (Windows NT 6.0) Presto/2.12.388 Version/12.14":                                                          "Presto",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_2 like Mac OS X) AppleWebKit/605.1.15 CriOS/120.0 Mobile/15E148 Safari/604.1": "WebKit",
		"NotGonaMatchMe": "Unknown",
	} {
		if got := parser.Parse(agent).BrowserEngine; got != want {
			t.Errorf("engine of %q = %q, want %q", agent, got, want)
		}
	}
}

func TestTelevisionsAreNotHandhelds(t *testing.T) {
	d := newParser(t).Parse("Mozilla/5.0 (SMART-TV; Linux; Tizen 5.0) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/2.2 Chrome/63.0.3239.84 TV Safari/537.36")

	if !d.IsDesktop || d.IsMobile || d.IsTablet {
		t.Errorf("tv: %+v", d)
	}
}

func TestAResultIsParsedOnceAndShared(t *testing.T) {
	parser := newParser(t)

	first, second := parser.Parse(windowsChrome), parser.Parse(windowsChrome)
	if first != second || parser.Cached() != 1 {
		t.Errorf("cached = %d, same = %v", parser.Cached(), first == second)
	}

	parser.ClearCache()
	if parser.Cached() != 0 {
		t.Errorf("cached after clear = %d", parser.Cached())
	}
}

func TestTheCacheCanBeTurnedOffOrExpire(t *testing.T) {
	off := newParser(t, browserdetect.WithCache(false))
	if off.Parse(firefox) == off.Parse(firefox) || off.Cached() != 0 {
		t.Error("a parser without cache must parse every time")
	}

	expiring := newParser(t, browserdetect.WithCacheInterval(0))
	if expiring.Parse(firefox) == expiring.Parse(firefox) {
		t.Error("an expired entry must be parsed again")
	}
}

func TestTheCacheNeverGrowsPastItsLimit(t *testing.T) {
	parser := newParser(t, browserdetect.WithCacheMaxEntries(3))

	for i := range 20 {
		parser.Parse(fmt.Sprintf("Mozilla/5.0 Firefox/%d.0", i))
		if parser.Cached() > 3 {
			t.Fatalf("cached = %d", parser.Cached())
		}
	}
}

func TestALongHeaderIsCutAtTheConfiguredLength(t *testing.T) {
	short := newParser(t, browserdetect.WithMaxHeaderLength(16))
	if got := short.Parse("Mozilla/5.0 (Windows NT 10.0) Chrome/120.0.0.0").UserAgent; got != "Mozilla/5.0 (Win" {
		t.Errorf("user agent = %q", got)
	}

	long := make([]byte, 5000)
	for i := range long {
		long[i] = 'a'
	}
	if got := len(newParser(t).Parse(string(long)).UserAgent); got != browserdetect.DefaultMaxHeaderLength {
		t.Errorf("length = %d", got)
	}

	if got := newParser(t, browserdetect.WithMaxHeaderLength(5)).Parse("aaaaé").UserAgent; got != "aaaa" {
		t.Errorf("a multibyte character was split: %q", got)
	}
}

func TestTheDefaultsArePHPDefaults(t *testing.T) {
	config := newParser(t).Config()

	if !config.Cache || config.CacheInterval != 10080*time.Second || config.MaxHeaderLength != 2048 {
		t.Errorf("config = %+v", config)
	}
}

func TestTheStandaloneFunctionUsesASharedParser(t *testing.T) {
	first, err := browserdetect.Parse(windowsChrome)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := browserdetect.Parse(windowsChrome)

	if !first.IsChrome || first != second {
		t.Error("the shared parser should cache")
	}
}

func TestTheResultSerializesWithThePHPKeys(t *testing.T) {
	d := newParser(t).Parse(firefox)

	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	if len(decoded) != 31 {
		t.Errorf("keys = %d, want 31", len(decoded))
	}
	for key, want := range d.ToMap() {
		if _, ok := decoded[key]; !ok {
			t.Errorf("missing %s (%v)", key, want)
		}
	}
	if decoded["isIE"] != false || decoded["isFirefox"] != true {
		t.Errorf("decoded = %v", decoded)
	}
}

func TestAValueIsReadByKey(t *testing.T) {
	d := newParser(t).Parse(firefox)

	for key, want := range map[string]any{
		"isFirefox": true, "browser_name": "Firefox 40.1", "browserVersionMajor": 40, "is_in_app": false, "is_ie": false,
	} {
		got, err := d.Get(key)
		if err != nil || got != want {
			t.Errorf("Get(%q) = %v, %v; want %v", key, got, err, want)
		}
	}

	if _, err := d.Get("BadMethod"); !errors.Is(err, browserdetect.ErrUnknownKey) {
		t.Errorf("error = %v", err)
	}
}

func TestDeviceTypeFollowsThePHPOrder(t *testing.T) {
	d := &browserdetect.Detection{}
	if d.DeviceType() != "Unknown" {
		t.Error("empty is unknown")
	}

	d.IsDesktop = true
	if d.DeviceType() != "Desktop" {
		t.Error("desktop")
	}

	d.IsBot = true
	if d.DeviceType() != "Bot" {
		t.Error("bot")
	}

	d.IsMobile = true
	if d.DeviceType() != "Mobile" {
		t.Error("mobile first")
	}
}
