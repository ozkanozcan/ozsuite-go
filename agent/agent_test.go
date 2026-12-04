package agent_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/agent"
)

// The vectors below come from jenssegers/agent's own test suite.

var operatingSystems = map[string]string{
	`Mozilla/5.0 (Windows NT 6.3; Trident/7.0; rv:11.0) like Gecko`:                                                                           "Windows",
	`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_6_8) AppleWebKit/537.13+ (KHTML, like Gecko) Version/5.1.7 Safari/534.57.2`:                    "OS X",
	`Mozilla/5.0 (iPad; CPU OS 5_1 like Mac OS X) AppleWebKit/534.46 (KHTML, like Gecko ) Version/5.1 Mobile/9B176 Safari/7534.48.3`:          "iOS",
	`Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:24.0) Gecko/20100101 Firefox/24.0`:                                                            "Ubuntu",
	`Mozilla/5.0 (BlackBerry; U; BlackBerry 9900; en) AppleWebKit/534.11+ (KHTML, like Gecko) Version/7.1.0.346 Mobile Safari/534.11+`:        "BlackBerryOS",
	`Mozilla/5.0 (Linux; U; Android 2.2; en-us; Nexus One Build/FRF91) AppleWebKit/533.1 (KHTML, like Gecko) Version/4.0 Mobile Safari/533.1`: "AndroidOS",
	`Mozilla/5.0 (X11; CrOS x86_64 6680.78.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/41.0.2272.102 Safari/537.36`:                      "ChromeOS",
	`Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/68.0.3440.106 Safari/537.36`:                     "Windows",
}

var browsers = map[string]string{
	`Mozilla/5.0 (Windows NT 6.3; Trident/7.0; rv:11.0) like Gecko`:                                                                                                "IE",
	`Mozilla/5.0 (iPad; CPU OS 6_0 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Version/6.0 Mobile/10A5355d Safari/8536.25`:                               "Safari",
	`Mozilla/5.0 (Windows; U; Win 9x 4.90; SG; rv:1.9.2.4) Gecko/20101104 Netscape/9.1.0285`:                                                                       "Netscape",
	`Mozilla/5.0 (Windows NT 6.1; Win64; x64; rv:25.0) Gecko/20100101 Firefox/25.0`:                                                                                "Firefox",
	`Mozilla/5.0 (Windows NT 6.2; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/32.0.1667.0 Safari/537.36`:                                             "Chrome",
	`Mozilla/5.0 (Windows; U; Windows NT 6.1; rv:2.2) Gecko/20110201`:                                                                                              "Mozilla",
	`Opera/9.80 (Windows NT 6.0) Presto/2.12.388 Version/12.14`:                                                                                                    "Opera",
	`Mozilla/5.0 (Windows NT 6.2; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/40.0.2214.115 Safari/537.36 OPR/27.0.1689.76`:                               "Opera",
	`Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/42.0.2311.135 Safari/537.36 Edge/12`:                                  "Edge",
	`Mozilla/5.0 (iPhone; CPU iPhone OS 6_0 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Version/6.0 Mobile/10A5376e Safari/8536.25`:                      "Safari",
	`Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/51.0.2704.103 Safari/537.36 Vivaldi/1.2.490.43`:                            "Vivaldi",
	`Mozilla/5.0 (Linux; U; Android 4.0.4; en-US; LT28h Build/6.1.E.3.7) AppleWebKit/534.31 (KHTML, like Gecko) UCBrowser/9.2.2.323 U3/0.8.0 Mobile Safari/534.31`: "UCBrowser",
	`Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/52.0.2743.116 Safari/537.36 Edge/15.15063`:                            "Edge",
	`Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/79.0.3945.29 Safari/537.36 Edg/79.0.309.18`:                           "Edge",
	`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_5) AppleWebKit/537.36 (KHTML, like Gecko) coc_coc_browser/86.0.180 Chrome/80.0.3987.180 Safari/537.36`:           "Coc Coc",
}

var robots = map[string]string{
	`Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)`:     "Googlebot",
	`facebookexternalhit/1.1 (+http(s)://www.facebook.com/externalhit_uatext.php)`: "Facebookexternalhit",
	`Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)`:      "Bingbot",
	`Twitterbot/1.0`: "Twitterbot",
	`Mozilla/5.0 (compatible; YandexBot/3.0; +http://yandex.com/bots)`: "Yandex",
}

var mobileDevices = map[string]string{
	`Mozilla/5.0 (iPhone; U; ru; CPU iPhone OS 4_2_1 like Mac OS X; ru) AppleWebKit/533.17.9 (KHTML, like Gecko) Version/5.0.2 Mobile/8C148a Safari/6533.18.5`: "iPhone",
	`Mozilla/5.0 (iPad; CPU OS 6_0 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Version/6.0 Mobile/10A5355d Safari/8536.25`:                           "iPad",
	`Mozilla/5.0 (Linux; U; Android 2.3.4; fr-fr; HTC Desire Build/GRJ22) AppleWebKit/533.1 (KHTML, like Gecko) Version/4.0 Mobile Safari/533.1`:               "HTC",
	`Mozilla/5.0 (BlackBerry; U; BlackBerry 9900; en) AppleWebKit/534.11+ (KHTML, like Gecko) Version/7.1.0.346 Mobile Safari/534.11+`:                         "BlackBerry",
	`Mozilla/5.0 (Linux; U; Android 2.2; en-us; Nexus One Build/FRF91) AppleWebKit/533.1 (KHTML, like Gecko) Version/4.0 Mobile Safari/533.1`:                  "Nexus",
	`Mozilla/5.0 (Linux; U; Android 4.0.3; en-us; ASUS Transformer Pad TF300T Build/IML74K) AppleWebKit/534.30 (KHTML, like Gecko) Version/4.0 Safari/534.30`:  "AsusTablet",
}

var desktopDevices = map[string]string{
	`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_11) AppleWebKit/601.1.56 (KHTML, like Gecko) Version/9.0 Safari/601.1.56`: "Macintosh",
}

var browserVersions = map[string]string{
	`Mozilla/5.0 (compatible; MSIE 10.6; Windows NT 6.1; Trident/5.0; InfoPath.2; SLCC1; .NET CLR 3.0.4506.2152; .NET CLR 3.5.30729; .NET CLR 2.0.50727) 3gpp-gba UNTRUSTED/1.0`: "10.6",
	`Mozilla/5.0 (Windows NT 6.3; Trident/7.0; rv:11.0) like Gecko`:                                                                                      "11.0",
	`Mozilla/5.0 (iPad; CPU OS 6_0 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Version/6.0 Mobile/10A5355d Safari/8536.25`:                     "6.0",
	`Mozilla/5.0 (Windows; U; Win 9x 4.90; SG; rv:1.9.2.4) Gecko/20101104 Netscape/9.1.0285`:                                                             "9.1.0285",
	`Mozilla/5.0 (Windows NT 6.1; Win64; x64; rv:25.0) Gecko/20100101 Firefox/25.0`:                                                                      "25.0",
	`Mozilla/5.0 (Windows NT 6.2; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/32.0.1667.0 Safari/537.36`:                                   "32.0.1667.0",
	`Mozilla/5.0 (Windows; U; Windows NT 6.1; rv:2.2) Gecko/20110201`:                                                                                    "2.2",
	`Opera/9.80 (Windows NT 6.0) Presto/2.12.388 Version/12.14`:                                                                                          "12.14",
	`Mozilla/5.0 (compatible; MSIE 9.0; Windows NT 6.1; de) Opera 11.51`:                                                                                 "11.51",
	`Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/42.0.2311.135 Safari/537.36 Edge/12`:                        "12",
	`Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/79.0.3945.29 Safari/537.36 Edg/79.0.309.18`:                 "79.0.309.18",
	`Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/51.0.2704.103 Safari/537.36 Vivaldi/1.2.490.43`:                  "1.2.490.43",
	`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_5) AppleWebKit/537.36 (KHTML, like Gecko) coc_coc_browser/86.0.180 Chrome/80.0.3987.180 Safari/537.36`: "86.0.180",
}

var operatingSystemVersions = map[string]string{
	`Mozilla/5.0 (Windows NT 6.3; Trident/7.0; rv:11.0) like Gecko`:                                                                           "6.3",
	`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_6_8) AppleWebKit/537.13+ (KHTML, like Gecko) Version/5.1.7 Safari/534.57.2`:                    "10_6_8",
	`Mozilla/5.0 (iPad; CPU OS 5_1 like Mac OS X) AppleWebKit/534.46 (KHTML, like Gecko ) Version/5.1 Mobile/9B176 Safari/7534.48.3`:          "5_1",
	`Mozilla/5.0 (BlackBerry; U; BlackBerry 9900; en) AppleWebKit/534.11+ (KHTML, like Gecko) Version/7.1.0.346 Mobile Safari/534.11+`:        "7.1.0.346",
	`Mozilla/5.0 (Linux; U; Android 2.2; en-us; Nexus One Build/FRF91) AppleWebKit/533.1 (KHTML, like Gecko) Version/4.0 Mobile Safari/533.1`: "2.2",
	`Mozilla/5.0 (X11; CrOS x86_64 6680.78.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/41.0.2272.102 Safari/537.36`:                      "6680.78.0",
}

var desktops = []string{
	`Mozilla/5.0 (Windows NT 6.3; Trident/7.0; rv:11.0) like Gecko`,
	`Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:24.0) Gecko/20100101 Firefox/24.0`,
	`Mozilla/5.0 (Windows; U; Win 9x 4.90; SG; rv:1.9.2.4) Gecko/20101104 Netscape/9.1.0285`,
	`Mozilla/5.0 (Windows NT 6.1; Win64; x64; rv:25.0) Gecko/20100101 Firefox/25.0`,
	`Mozilla/5.0 (Windows NT 6.2; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/32.0.1667.0 Safari/537.36`,
	`Mozilla/5.0 (Windows; U; Windows NT 6.1; rv:2.2) Gecko/20110201`,
	`Opera/9.80 (Windows NT 6.0) Presto/2.12.388 Version/12.14`,
	`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_6_8) AppleWebKit/537.13+ (KHTML, like Gecko) Version/5.1.7 Safari/534.57.2`,
}

var phones = []string{
	`Mozilla/5.0 (iPhone; U; ru; CPU iPhone OS 4_2_1 like Mac OS X; ru) AppleWebKit/533.17.9 (KHTML, like Gecko) Version/5.0.2 Mobile/8C148a Safari/6533.18.5`,
	`Mozilla/5.0 (Linux; U; Android 2.3.4; fr-fr; HTC Desire Build/GRJ22) AppleWebKit/533.1 (KHTML, like Gecko) Version/4.0 Mobile Safari/533.1`,
	`Mozilla/5.0 (BlackBerry; U; BlackBerry 9900; en) AppleWebKit/534.11+ (KHTML, like Gecko) Version/7.1.0.346 Mobile Safari/534.11+`,
	`Mozilla/5.0 (Linux; U; Android 2.2; en-us; Nexus One Build/FRF91) AppleWebKit/533.1 (KHTML, like Gecko) Version/4.0 Mobile Safari/533.1`,
}

func TestLanguages(t *testing.T) {
	cases := map[string][]string{
		`nl-NL,nl;q=0.8,en-US;q=0.6,en;q=0.4`: {"nl-nl", "nl", "en-us", "en"},
		`en;q=0.4,en-US,nl;q=0.6`:             {"en-us", "nl", "en"},
		``:                                    nil,
		`  `:                                  nil,
		`en;q=0.5,fr;q=0.5,de`:                {"de", "en", "fr"},
		`en;q=0.2,EN;q=0.9`:                   {"en"},
		`en,,fr;q=abc`:                        {"en", "fr"},
	}
	for header, want := range cases {
		a := agent.New("", agent.WithHeader("Accept-Language", header))
		if got := a.Languages(); !reflect.DeepEqual(got, want) {
			t.Errorf("Languages(%q) = %v, want %v", header, got, want)
		}
	}
	if got := agent.ParseAcceptLanguage("tr-TR, tr;q=0.9"); !reflect.DeepEqual(got, []string{"tr-tr", "tr"}) {
		t.Errorf("ParseAcceptLanguage = %v", got)
	}
}

func TestOperatingSystems(t *testing.T) {
	for ua, platform := range operatingSystems {
		a := agent.New(ua)
		if got := a.Platform(); got != platform {
			t.Errorf("Platform(%q) = %q, want %q", ua, got, platform)
		}
		if !a.Is(platform) {
			t.Errorf("Is(%q) false for %q", platform, ua)
		}
	}
}

func TestBrowsers(t *testing.T) {
	for ua, browser := range browsers {
		a := agent.New(ua)
		if got := a.Browser(); got != browser {
			t.Errorf("Browser(%q) = %q, want %q", ua, got, browser)
		}
		if !a.Is(browser) {
			t.Errorf("Is(%q) false for %q", browser, ua)
		}
	}
}

func TestRobots(t *testing.T) {
	for ua, robot := range robots {
		a := agent.New(ua)
		if !a.IsRobot() {
			t.Errorf("IsRobot(%q) = false", ua)
		}
		if got := a.Robot(); got != robot {
			t.Errorf("Robot(%q) = %q, want %q", ua, got, robot)
		}
		if a.IsDesktop() || a.IsMobile() || a.IsTablet() || a.IsPhone() {
			t.Errorf("a robot is also a device: %q", ua)
		}
		if a.DeviceType() != agent.DeviceRobot {
			t.Errorf("DeviceType(%q) = %q", ua, a.DeviceType())
		}
	}
	if a := agent.New(""); a.Robot() != "" || a.IsRobot() {
		t.Error("an empty user agent is not a robot")
	}
}

func TestMobileDevices(t *testing.T) {
	for ua, device := range mobileDevices {
		a := agent.New(ua)
		if got := a.Device(); got != device {
			t.Errorf("Device(%q) = %q, want %q", ua, got, device)
		}
		if !a.IsMobile() || a.IsDesktop() || a.IsRobot() {
			t.Errorf("mobile flags wrong for %q", ua)
		}
		if !a.Is(device) {
			t.Errorf("Is(%q) false for %q", device, ua)
		}
	}
}

func TestDesktopDevices(t *testing.T) {
	for ua, device := range desktopDevices {
		a := agent.New(ua)
		if got := a.Device(); got != device {
			t.Errorf("Device(%q) = %q, want %q", ua, got, device)
		}
		if a.IsMobile() || !a.IsDesktop() || a.IsTablet() || a.IsPhone() || a.IsRobot() {
			t.Errorf("desktop flags wrong for %q", ua)
		}
		if !a.Is(device) {
			t.Errorf("Is(%q) false", device)
		}
	}
}

func TestVersions(t *testing.T) {
	for ua, want := range browserVersions {
		a := agent.New(ua)
		if got := a.Version(a.Browser()); got != want {
			t.Errorf("Version(%q) of %q = %q, want %q", a.Browser(), ua, got, want)
		}
	}
	for ua, want := range operatingSystemVersions {
		a := agent.New(ua)
		if got := a.Version(a.Platform()); got != want {
			t.Errorf("Version(%q) of %q = %q, want %q", a.Platform(), ua, got, want)
		}
	}
	for _, browser := range browsers {
		if got := agent.New("FAKE").Version(browser); got != "" {
			t.Errorf("Version(%q) of FAKE = %q", browser, got)
		}
	}
	if agent.New("x").Version("") != "" || agent.New("x").Version("NoSuchProperty") != "" {
		t.Error("unknown properties have no version")
	}
}

func TestVersionFloat(t *testing.T) {
	cases := map[string]float64{
		`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_6_8) AppleWebKit/537.13+ (KHTML, like Gecko) Version/5.1.7 Safari/534.57.2`: 10.68,
		`Mozilla/5.0 (Windows NT 6.1; Win64; x64; rv:25.0) Gecko/20100101 Firefox/25.0`:                                        25,
		`Mozilla/5.0 (Windows NT 6.2; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/32.0.1667.0 Safari/537.36`:     32.01667,
	}
	for ua, want := range cases {
		a := agent.New(ua)
		name := a.Platform()
		if strings.Contains(ua, "Firefox") || strings.Contains(ua, "Chrome") {
			name = a.Browser()
		}
		if got := a.VersionFloat(name); got != want {
			t.Errorf("VersionFloat(%q) = %v, want %v", name, got, want)
		}
	}
	if agent.New("FAKE").VersionFloat("Chrome") != 0 {
		t.Error("no version is 0")
	}
}

func TestDeviceClasses(t *testing.T) {
	for _, ua := range desktops {
		a := agent.New(ua)
		if !a.IsDesktop() || a.IsMobile() || a.IsTablet() || a.IsPhone() || a.IsRobot() || a.DeviceType() != agent.DeviceDesktop {
			t.Errorf("not a plain desktop: %q (%s)", ua, a.DeviceType())
		}
	}
	for _, ua := range phones {
		a := agent.New(ua)
		if !a.IsPhone() || !a.IsMobile() || a.IsDesktop() || a.IsTablet() || a.IsRobot() || a.DeviceType() != agent.DevicePhone {
			t.Errorf("not a plain phone: %q (%s)", ua, a.DeviceType())
		}
	}
	tablet := agent.New(`Mozilla/5.0 (iPad; CPU OS 6_0 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Version/6.0 Mobile/10A5355d Safari/8536.25`)
	if !tablet.IsTablet() || tablet.IsPhone() || !tablet.IsMobile() || tablet.IsDesktop() || tablet.DeviceType() != agent.DeviceTablet {
		t.Error("iPad should be a tablet")
	}
	if agent.New("curl-ish nothing").DeviceType() != agent.DeviceDesktop {
		t.Log("unknown clients are desktops, like the PHP package")
	}
}

func TestModernDevices(t *testing.T) {
	cases := []struct {
		ua       string
		device   agent.DeviceType
		browser  string
		platform string
	}{
		{`Mozilla/5.0 (Linux; Android 13; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36`, agent.DevicePhone, "Chrome", "AndroidOS"},
		{`Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Mobile/15E148 Safari/604.1`, agent.DevicePhone, "Safari", "iOS"},
		{`Mozilla/5.0 (Linux; Android 12; SM-X906C) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36`, agent.DeviceTablet, "Chrome", "AndroidOS"},
		{`Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36`, agent.DeviceDesktop, "Chrome", "Windows"},
		{`Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0`, agent.DeviceDesktop, "Firefox", "Linux"},
		{`Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.1 Safari/605.1.15`, agent.DeviceDesktop, "Safari", "OS X"},
		{`Mozilla/5.0 (Linux; Android 10; Pixel 4) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36 EdgA/120.0.0.0`, agent.DevicePhone, "Edge", "AndroidOS"},
	}
	for _, c := range cases {
		a := agent.New(c.ua)
		if a.DeviceType() != c.device || a.Browser() != c.browser || a.Platform() != c.platform {
			t.Errorf("%q = %s/%s/%s, want %s/%s/%s", c.ua, a.DeviceType(), a.Browser(), a.Platform(), c.device, c.browser, c.platform)
		}
	}
}

func TestIsIsCaseInsensitiveAndUnknown(t *testing.T) {
	a := agent.New(`Mozilla/5.0 (Windows NT 6.1; Win64; x64; rv:25.0) Gecko/20100101 Firefox/25.0`)
	if !a.Is("firefox") || !a.Is("WINDOWS") || a.Is("Chrome") || a.Is("NoSuchRule") || a.Is("") {
		t.Error("Is is wrong")
	}
}

func TestMatch(t *testing.T) {
	a := agent.New(`Mozilla/5.0 (X11; Linux x86_64) Firefox/121.0`)
	ok, err := a.Match(`firefox/1[0-9]+`)
	if err != nil || !ok {
		t.Errorf("Match = %v, %v", ok, err)
	}
	if ok, _ := a.Match(`chrome`); ok {
		t.Error("chrome should not match")
	}
	if _, err := a.Match(`(`); err == nil {
		t.Error("expected an error for an invalid pattern")
	}
	if _, err := a.Match(`a(?!b)`); err == nil {
		t.Error("lookahead is not supported and should be an error")
	}
}

func TestHeadersMakeAClientMobile(t *testing.T) {
	desktopUA := `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36`
	cases := map[string]http.Header{
		"wap accept": {"Accept": {"text/vnd.wap.wml, */*"}},
		"obml":       {"Accept": {"application/x-obml2d"}},
		"profile":    {"X-Wap-Profile": {"http://x/y.xml"}},
		"ua-cpu":     {"Ua-Cpu": {"ARM"}},
		"lowercase":  {"x-wap-profile": {"x"}},
	}
	for name, h := range cases {
		a := agent.New(desktopUA, agent.WithHeaders(h))
		if !a.IsMobile() || a.IsDesktop() {
			t.Errorf("%s: should be mobile", name)
		}
	}
	if a := agent.New(desktopUA, agent.WithHeader("Accept", "text/html")); a.IsMobile() {
		t.Error("a plain Accept header is not mobile")
	}
}

func TestAlternativeUserAgentHeaders(t *testing.T) {
	a := agent.New("", agent.WithHeader("X-Operamini-Phone-UA", "Mozilla/5.0 (iPhone; CPU iPhone OS 6_0 like Mac OS X)"))
	if a.Device() != "iPhone" || a.UserAgent() == "" {
		t.Errorf("alt header not used: %q / %q", a.UserAgent(), a.Device())
	}
	b := agent.New("Real UA", agent.WithHeader("X-Device-User-Agent", "other"))
	if b.UserAgent() != "Real UA" {
		t.Error("the real user agent must win")
	}
}

func TestCloudFront(t *testing.T) {
	h := func(m, t, d string) []agent.Option {
		return []agent.Option{
			agent.WithHeader("Cloudfront-Is-Mobile-Viewer", m),
			agent.WithHeader("Cloudfront-Is-Tablet-Viewer", t),
			agent.WithHeader("Cloudfront-Is-Desktop-Viewer", d),
		}
	}
	a := agent.New("Amazon CloudFront", h("true", "false", "false")...)
	if !a.IsMobile() || a.IsTablet() || a.IsDesktop() || a.DeviceType() != agent.DevicePhone {
		t.Error("CloudFront mobile viewer")
	}
	b := agent.New("Amazon CloudFront", h("false", "true", "false")...)
	if !b.IsTablet() || b.IsDesktop() {
		t.Error("CloudFront tablet viewer")
	}
	c := agent.New("Amazon CloudFront", h("false", "false", "true")...)
	if !c.IsDesktop() || c.IsMobile() {
		t.Error("CloudFront desktop viewer")
	}
	d := agent.New("Amazon CloudFront")
	if !d.IsDesktop() && d.IsMobile() {
		t.Error("without headers CloudFront falls back to the user agent rules")
	}
	// The headers are ignored for any other user agent.
	e := agent.New("Mozilla/5.0 (Windows NT 10.0; Win64; x64)", h("true", "true", "false")...)
	if e.IsMobile() || e.IsTablet() || !e.IsDesktop() {
		t.Error("CloudFront headers must only count for the CloudFront user agent")
	}
}

func TestFromRequestAndHeaders(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("User-Agent", phones[0])
	r.Header.Set("Accept-Language", "tr,en;q=0.5")
	a := agent.FromRequest(r)
	if !a.IsPhone() || !reflect.DeepEqual(a.Languages(), []string{"tr", "en"}) || a.Header("Accept-Language") == "" {
		t.Errorf("FromRequest: %+v", a.Parse())
	}
	if b := agent.FromHeaders(r.Header); b.Device() != "iPhone" {
		t.Error("FromHeaders")
	}
	if c := agent.FromRequest(nil); c.UserAgent() != "" || c.IsRobot() {
		t.Error("nil request")
	}
}

func TestParse(t *testing.T) {
	a := agent.New(desktops[4], agent.WithHeader("Accept-Language", "nl"))
	got := a.Parse()
	want := agent.Info{
		UserAgent: desktops[4], Browser: "Chrome", BrowserVersion: "32.0.1667.0", Platform: "Windows", PlatformVersion: "6.2",
		Device: "WebKit", DeviceType: agent.DeviceDesktop, IsDesktop: true, Languages: []string{"nl"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse = %+v\nwant %+v", got, want)
	}
	r := agent.New("Twitterbot/1.0").Parse()
	if !r.IsRobot || r.Robot != "Twitterbot" || r.DeviceType != agent.DeviceRobot {
		t.Errorf("robot info: %+v", r)
	}
}

func TestLongUserAgentIsCapped(t *testing.T) {
	long := strings.Repeat("a", agent.MaxUserAgentLength) + " iPhone"
	a := agent.New(long)
	if a.Device() == "iPhone" {
		t.Error("detection rules must only look at the first 500 bytes")
	}
	if a.UserAgent() != long {
		t.Error("UserAgent returns the whole value")
	}
}

func TestEmptyUserAgent(t *testing.T) {
	a := agent.New("")
	if a.Browser() != "" || a.Platform() != "" || a.Device() != "" || a.IsMobile() || a.IsTablet() || !a.IsDesktop() {
		t.Errorf("empty: %+v", a.Parse())
	}
}

func TestRulesCompileAndRobotsDoNotHitBrowsers(t *testing.T) {
	// Touching every rule compiles the tables; a bad pattern panics here.
	agent.New("x").Parse()
	for _, ua := range append(desktops, phones...) {
		if agent.New(ua).IsRobot() {
			t.Errorf("a browser is not a robot: %q", ua)
		}
	}
	for _, ua := range []string{"curl/8.4.0", "Wget/1.21", "python-requests/2.31", "Go-http-client/1.1",
		"Mozilla/5.0 (compatible; AhrefsBot/7.0; +http://ahrefs.com/robot/)", "Mozilla/5.0 (compatible; SemrushBot/7~bl; +http://www.semrush.com/bot.html)",
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; GPTBot/1.0; +https://openai.com/gptbot)", "Some Crawler 1.0"} {
		if !agent.New(ua).IsRobot() {
			t.Errorf("expected a robot: %q", ua)
		}
	}
	if agent.New("Mozilla/5.0 (Linux; Android 9; CUBOT_X19) AppleWebKit/537.36 Chrome/120.0 Mobile Safari/537.36").IsRobot() {
		t.Error("a phone brand ending in bot is not a robot")
	}
}

func TestConcurrentUse(t *testing.T) {
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for _, ua := range desktops {
				_ = agent.New(ua).Parse()
			}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}

func BenchmarkParse(b *testing.B) {
	ua := desktops[4]
	for i := 0; i < b.N; i++ {
		agent.New(ua).Parse()
	}
}
