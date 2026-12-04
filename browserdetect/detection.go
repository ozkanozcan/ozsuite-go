// Package browserdetect finds out the browser, platform, rendering engine and
// device behind a User-Agent, and whether the visitor is on a phone, a tablet
// or a desktop, is a bot, or looks at your page inside an app.
//
// It is the framework-independent core of the Laravel Go package
// github.com/ozkanozcan/ozsuite-go/laravelgo/browserdetect and the
// counterpart of the PHP package hisorange/browser-detect. It is a community
// package, not an official Laravel package.
//
// Names and versions come from the bundled uap-core regex database, bots from
// the crawler-user-agents list, and the rules for phones, tablets, engines and
// in-app browsers are in this module.
//
//	parser, _ := browserdetect.New()
//	d := parser.Parse(r.UserAgent())
//	if d.IsMobile { ... }
package browserdetect

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnknownKey means Get was asked for a result key that does not exist. It
// mirrors the PHP package's BadMethodCallException.
var ErrUnknownKey = errors.New("browserdetect: unknown result key")

// Detection is what the parser found out about one User-Agent. It is the
// counterpart of the PHP package's Result object. The JSON tags are the PHP
// keys, so a result can be stored or sent to JavaScript unchanged.
//
// Values the parser could not find keep the PHP defaults: "Unknown" for
// families and the engine, 0 for version pieces, an empty string for versions
// and the device model. BrowserName and PlatformName are empty when the
// family is unknown, exactly as in the PHP package.
//
// A Detection returned by a [Parser] is shared by every caller that parsed
// the same User-Agent: treat it as read-only.
type Detection struct {
	UserAgent string `json:"userAgent"`

	IsMobile  bool `json:"isMobile"`
	IsTablet  bool `json:"isTablet"`
	IsDesktop bool `json:"isDesktop"`
	IsBot     bool `json:"isBot"`

	IsChrome  bool `json:"isChrome"`
	IsFirefox bool `json:"isFirefox"`
	IsOpera   bool `json:"isOpera"`
	IsSafari  bool `json:"isSafari"`
	IsEdge    bool `json:"isEdge"`
	IsInApp   bool `json:"isInApp"`
	IsIE      bool `json:"isIE"`

	BrowserName         string `json:"browserName"`
	BrowserFamily       string `json:"browserFamily"`
	BrowserVersion      string `json:"browserVersion"`
	BrowserVersionMajor int    `json:"browserVersionMajor"`
	BrowserVersionMinor int    `json:"browserVersionMinor"`
	BrowserVersionPatch int    `json:"browserVersionPatch"`
	BrowserEngine       string `json:"browserEngine"`

	PlatformName         string `json:"platformName"`
	PlatformFamily       string `json:"platformFamily"`
	PlatformVersion      string `json:"platformVersion"`
	PlatformVersionMajor int    `json:"platformVersionMajor"`
	PlatformVersionMinor int    `json:"platformVersionMinor"`
	PlatformVersionPatch int    `json:"platformVersionPatch"`

	IsWindows bool `json:"isWindows"`
	IsLinux   bool `json:"isLinux"`
	IsMac     bool `json:"isMac"`
	IsAndroid bool `json:"isAndroid"`

	DeviceFamily string `json:"deviceFamily"`
	DeviceModel  string `json:"deviceModel"`
}

// newDetection returns the result of an empty parse: the PHP defaults.
func newDetection() Detection {
	return Detection{
		UserAgent:      "Unknown",
		BrowserName:    "Unknown",
		BrowserFamily:  "Unknown",
		BrowserEngine:  "Unknown",
		PlatformName:   "Unknown",
		PlatformFamily: "Unknown",
		DeviceFamily:   "Unknown",
	}
}

// DeviceType is "Mobile", "Tablet", "Bot", "Desktop" or "Unknown", checked in
// this order (a mobile crawler is "Mobile").
func (d *Detection) DeviceType() string {
	switch {
	case d.IsMobile:
		return "Mobile"
	case d.IsTablet:
		return "Tablet"
	case d.IsBot:
		return "Bot"
	case d.IsDesktop:
		return "Desktop"
	default:
		return "Unknown"
	}
}

// IsIEVersion reports whether this is Internet Explorer and its version
// satisfies the comparison with version. The operators are =, ==, <, <=, >,
// >=, !=, <>, and eq, lt, le, gt, ge, ne. An unknown operator is false.
func (d *Detection) IsIEVersion(version int, operator string) bool {
	return d.IsIE && satisfies(compareVersions(d.BrowserVersion, fmt.Sprint(version)), operator)
}

// ToMap returns the result as a map with the PHP keys (toArray()).
func (d *Detection) ToMap() map[string]any {
	return map[string]any{
		"userAgent": d.UserAgent, "isMobile": d.IsMobile, "isTablet": d.IsTablet, "isDesktop": d.IsDesktop,
		"isBot": d.IsBot, "isChrome": d.IsChrome, "isFirefox": d.IsFirefox, "isOpera": d.IsOpera,
		"isSafari": d.IsSafari, "isEdge": d.IsEdge, "isInApp": d.IsInApp, "isIE": d.IsIE,
		"browserName": d.BrowserName, "browserFamily": d.BrowserFamily, "browserVersion": d.BrowserVersion,
		"browserVersionMajor": d.BrowserVersionMajor, "browserVersionMinor": d.BrowserVersionMinor,
		"browserVersionPatch": d.BrowserVersionPatch, "browserEngine": d.BrowserEngine,
		"platformName": d.PlatformName, "platformFamily": d.PlatformFamily, "platformVersion": d.PlatformVersion,
		"platformVersionMajor": d.PlatformVersionMajor, "platformVersionMinor": d.PlatformVersionMinor,
		"platformVersionPatch": d.PlatformVersionPatch,
		"isWindows":            d.IsWindows, "isLinux": d.IsLinux, "isMac": d.IsMac, "isAndroid": d.IsAndroid,
		"deviceFamily": d.DeviceFamily, "deviceModel": d.DeviceModel,
	}
}

// Get reads one value by its PHP key ("isBot", "browserName") or its
// snake_case form ("is_bot", "browser_name"). It is what the Blade directive
// @browser('isBot') calls. It returns an error wrapping [ErrUnknownKey] when
// the result has no such key.
func (d *Detection) Get(key string) (any, error) {
	if value, ok := d.ToMap()[camelCase(key)]; ok {
		return value, nil
	}

	return nil, fmt.Errorf("%w: %q", ErrUnknownKey, key)
}

// camelCase turns is_in_app into isInApp and is_ie into isIE; PHP keys pass
// through.
func camelCase(key string) string {
	if !strings.Contains(key, "_") {
		return key
	}

	var out strings.Builder
	upper := false

	for _, c := range key {
		switch {
		case c == '_':
			upper = true
		case upper:
			out.WriteString(strings.ToUpper(string(c)))
			upper = false
		default:
			out.WriteRune(c)
		}
	}

	if out.String() == "isIe" {
		return "isIE"
	}

	return out.String()
}
