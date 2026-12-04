package browserdetect

import (
	_ "embed" // the uap-core database
	"fmt"
	"regexp"
	"strings"
	"sync"

	agents "github.com/monperrus/crawler-user-agents"
	"github.com/ua-parser/uap-go/uaparser"
	"go.yaml.in/yaml/v3"
)

//go:embed data/regexes.yaml
var regexesYAML []byte

// Phones and tablets, engines and televisions: the rules of this module, the
// same as in the Rust crate laravel-browser-detect.
const (
	tabletRule = `(?i)ipad|tablet|kindle|silk/|playbook|\bkf[a-z]{2,6}\b build|nexus (?:7|9|10)\b|xoom|\bsm-[tx]\d|\bgt-p\d|\bgt-n(?:5|8)\d{3}|\bsch-i(?:800|905)|lenovo[ _]?tab|\btb-\d{3}|mediapad|ideatab|mi pad|\bnook\b|touchpad|windows nt [\d.]+; arm; touch|\bsilk-accelerated`
	mobileRule = `(?i)mobile|iphone|ipod|android|blackberry|bb10|windows phone|windows ce|iemobile|opera mini|opera mobi|symbian|symbos|series ?60|\bs60\b|webos|hpwos|\bpalm|nokia|fennec|\bbada\b|tizen|meego|maemo|ucweb|netfront|up\.browser|up\.link|docomo|kddi|softbank|j2me|midp|cldc|blazer|minimo|nintendo (?:3ds|dsi)|crmo|crios`
	tvRule     = `(?i)smart-?tv|hbbtv|googletv|google tv|appletv|android tv|bravia|crkey|\baft[a-z0-9]+ build|netcast|viera|\broku\b|playstation|xbox|nintendo (?:switch|wii)|web0s|webos.*\btv\b|tizen.*\btv\b`
)

var (
	tablet        = regexp.MustCompile(tabletRule)
	mobile        = regexp.MustCompile(mobileRule)
	tv            = regexp.MustCompile(tvRule)
	chromeVersion = regexp.MustCompile(`(?i)\bchrome/(\d+)`)
	edgeLegacy    = regexp.MustCompile(`(?i)\bedge/\d`)
	operaBlink    = regexp.MustCompile(`(?i)\bopr/\d|opera gx|\bopios/`)
)

var (
	uapOnce   sync.Once
	uapParser *uaparser.Parser
	uapErr    error
)

// uap returns the shared uap-core parser, built on first use.
func uap() (*uaparser.Parser, error) {
	uapOnce.Do(func() {
		var definitions uaparser.RegexDefinitions
		if err := yaml.Unmarshal(regexesYAML, &definitions); err != nil {
			uapErr = fmt.Errorf("browserdetect: loading the bundled regexes.yaml: %w", err)

			return
		}

		uapParser, uapErr = uaparser.New(uaparser.WithRegexDefinitions(definitions))
		if uapErr != nil {
			uapErr = fmt.Errorf("browserdetect: building the parser: %w", uapErr)
		}
	})

	return uapParser, uapErr
}

// analyze runs every stage on one, already truncated, User-Agent.
func analyze(p *uaparser.Parser, agent string) *Detection {
	d := newDetection()
	d.UserAgent = agent

	uaStage(p, agent, &d)
	isMobile, isTablet := formStage(agent, d.DeviceFamily)
	d.IsBot = agents.IsCrawler(agent)

	if engine := engineOf(agent); engine != "" {
		d.BrowserEngine = engine
	}

	finish(agent, &d, isMobile, isTablet)

	return &d
}

// uaStage reads browser, platform and device from the uap-core database.
func uaStage(p *uaparser.Parser, agent string, d *Detection) {
	client := p.Parse(agent)

	if client.UserAgent.Family != "Other" {
		d.BrowserFamily = client.UserAgent.Family
		d.BrowserVersionMajor = leadingInt(client.UserAgent.Major)
		d.BrowserVersionMinor = leadingInt(client.UserAgent.Minor)
		d.BrowserVersionPatch = leadingInt(client.UserAgent.Patch)
	}

	if client.Os.Family != "Other" {
		d.PlatformFamily = client.Os.Family
		d.PlatformVersionMajor = leadingInt(client.Os.Major)
		d.PlatformVersionMinor = leadingInt(client.Os.Minor)
		d.PlatformVersionPatch = leadingInt(client.Os.Patch)
	}

	// "Generic Smartphone" and "Spider" name a class of devices, not a device.
	family := client.Device.Family
	if family == "Other" || strings.HasPrefix(family, "Generic") || family == "Spider" {
		return
	}

	// The brand reads like the PHP package's device family ("Apple").
	d.DeviceFamily = family
	if brand := client.Device.Brand; brand != "" && !strings.HasPrefix(brand, "Generic") {
		d.DeviceFamily = brand
	}

	d.DeviceModel = client.Device.Model
	if d.DeviceModel == "" {
		d.DeviceModel = family
	}
}

// formStage decides mobile or tablet from the User-Agent and the device name.
func formStage(agent, device string) (isMobile, isTablet bool) {
	if tv.MatchString(agent) {
		return false, false
	}

	device = strings.ToLower(device)
	android := containsFold(agent, "android")
	mobileToken := containsFold(agent, "mobile")

	// Tablets first, because most tablets also look like phones.
	if tablet.MatchString(agent) || strings.Contains(device, "ipad") || strings.Contains(device, "tablet") ||
		(android && !mobileToken) {
		return false, true
	}

	return mobile.MatchString(agent), false
}

// engineOf names the rendering engine from the tokens browsers announce, or
// returns "" when it cannot tell.
func engineOf(agent string) string {
	lower := strings.ToLower(agent)
	has := func(needle string) bool { return strings.Contains(lower, needle) }

	switch {
	case has("iphone") || has("ipad") || has("ipod"):
		return "WebKit" // every browser on iOS has to use WebKit
	case edgeLegacy.MatchString(agent):
		return "EdgeHTML"
	case has("trident/") || has("msie ") || has("iemobile"):
		return "Trident"
	case has("presto/") || (has("opera/") && !has("opr/") && !has("chrome")):
		return "Presto"
	case has("goanna/"):
		return "Goanna"
	case has("chrome/") || has("chromium/") || operaBlink.MatchString(agent):
		if m := chromeVersion.FindStringSubmatch(agent); m != nil && leadingInt(m[1]) < 28 {
			return "WebKit"
		}

		return "Blink"
	case has("applewebkit"):
		return "WebKit"
	case has("khtml"):
		return "KHTML"
	case has("gecko/") || has("firefox/"):
		return "Gecko"
	case has("netfront"):
		return "NetFront"
	case has("lynx/") || has("links (") || has("elinks/") || has("w3m/"):
		return "Text-based"
	default:
		return ""
	}
}

// finish is the final stage of the PHP package (BrowserDetect): one device
// class, Prerender, vendor flags and display names.
func finish(agent string, d *Detection, isMobile, isTablet bool) {
	// Exactly one of mobile, tablet and desktop. A tablet that also looks like a
	// phone is a tablet.
	d.IsTablet = isTablet
	d.IsMobile = isMobile && !isTablet
	d.IsDesktop = !isMobile && !isTablet

	// Prerender is a headless desktop Chrome, or a mobile one on Android.
	if containsFold(agent, "prerender") {
		d.IsBot = true
		d.IsMobile = containsFold(agent, "android")
		d.IsTablet = false
		d.IsDesktop = !d.IsMobile
	}

	if d.BrowserFamily != "Unknown" {
		family := strings.ToLower(d.BrowserFamily)

		// The same precedence as the PHP chain: the first vendor that matches wins.
		switch {
		case strings.Contains(family, "chrom"):
			d.IsChrome = true
		case strings.Contains(family, "firefox"):
			d.IsFirefox = true
		case strings.Contains(family, "opera"):
			d.IsOpera = true
		case strings.Contains(family, "safari"):
			d.IsSafari = true
		case isInternetExplorer(family):
			d.IsIE = true
		case strings.Contains(family, "edge"):
			d.IsEdge = true
		}

		d.BrowserVersion = humanVersion(d.BrowserVersionMajor, d.BrowserVersionMinor, d.BrowserVersionPatch)
		d.BrowserName = strings.TrimSpace(d.BrowserFamily + " " + d.BrowserVersion)
	} else {
		d.BrowserName = ""
	}

	if d.PlatformFamily != "Unknown" {
		platform := strings.ToLower(d.PlatformFamily)

		d.PlatformVersion = humanVersion(d.PlatformVersionMajor, d.PlatformVersionMinor, d.PlatformVersionPatch)
		d.PlatformName = strings.TrimSpace(d.PlatformFamily + " " + d.PlatformVersion)

		switch {
		case strings.Contains(platform, "windows"):
			d.IsWindows = true
		case strings.Contains(platform, "android"):
			d.IsAndroid = true
		case strings.Contains(platform, "mac") || strings.Contains(platform, "ios"):
			d.IsMac = true
		case isLinux(platform):
			d.IsLinux = true
		}
	} else {
		d.PlatformName = ""
	}

	d.IsInApp = isInApp(agent)
}

// isInternetExplorer matches IE, IE Mobile, Internet Explorer and anything
// Trident, as whole words, so Safari or Mobile Safari never match.
func isInternetExplorer(family string) bool {
	return family == "ie" || strings.HasPrefix(family, "ie ") || strings.Contains(family, "explorer") ||
		strings.Contains(family, "trident")
}

// isLinux covers Linux and the distributions uap-core names on their own.
func isLinux(platform string) bool {
	for _, name := range []string{
		"linux", "ubuntu", "debian", "fedora", "red hat", "centos", "mint", "arch", "gentoo", "suse",
		"slackware", "chrome os", "mandriva", "kubuntu",
	} {
		if strings.Contains(platform, name) {
			return true
		}
	}

	return false
}

// isInApp reports whether the page is rendered inside an application, with
// the rules of hisorange/browser-detect: a WebView, Twitter, WeChat, an iOS
// device with no "Safari/" after it, an Android build with "wv".
func isInApp(agent string) bool {
	lower := strings.ToLower(agent)

	for _, token := range []string{"webview", "twitter", "micromessenger"} {
		if strings.Contains(lower, token) {
			return true
		}
	}

	// (iPhone|iPod|iPad)(?!.*Safari/): some occurrence of an iOS device token
	// with no "safari/" after it. The last occurrence has the shortest tail.
	end := -1
	for _, token := range []string{"iphone", "ipod", "ipad"} {
		if at := strings.LastIndex(lower, token); at >= 0 && at+len(token) > end {
			end = at + len(token)
		}
	}

	if end >= 0 && !strings.Contains(lower[end:], "safari/") {
		return true
	}

	// Android.*wv
	if at := strings.Index(lower, "android"); at >= 0 && strings.Contains(lower[at+len("android"):], "wv") {
		return true
	}

	return false
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), needle)
}
