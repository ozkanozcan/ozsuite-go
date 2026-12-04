package agent

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// MaxUserAgentLength is the number of bytes of a user agent the detection rules
// look at (Mobile Detect cuts at 500 too). The robot check sees the whole value.
const MaxUserAgentLength = 500

// DeviceType is the coarse kind of client, as returned by [Agent.DeviceType].
type DeviceType string

// The device types.
const (
	// DeviceDesktop is a desktop or laptop browser (also the answer for an empty user agent).
	DeviceDesktop DeviceType = "desktop"
	// DevicePhone is a mobile phone.
	DevicePhone DeviceType = "phone"
	// DeviceTablet is a tablet.
	DeviceTablet DeviceType = "tablet"
	// DeviceRobot is a crawler or other automated client.
	DeviceRobot DeviceType = "robot"
	// DeviceOther is anything else.
	DeviceOther DeviceType = "other"
)

// uaHeaders are the headers that carry the real user agent when a proxy or a
// mobile gateway replaces User-Agent. They are only used when User-Agent is empty.
var uaHeaders = []string{
	"X-Device-User-Agent", "X-Original-User-Agent", "X-Operamini-Phone-Ua", "X-Skyfire-Phone",
	"X-Bolt-Phone-Ua", "Device-Stock-Ua", "X-Ucbrowser-Device-Ua",
}

// mobileHeaders are headers whose mere presence marks a mobile client.
var mobileHeaders = []string{
	"X-Wap-Profile", "X-Wap-Clientid", "Wap-Connection", "Profile", "X-Operamini-Phone-Ua",
	"X-Nokia-Ipaddress", "X-Nokia-Gateway-Id", "X-Orange-Id", "X-Vodafone-3gpdpcontext",
	"X-Huawei-Userid", "Ua-Os", "X-Mobile-Gateway", "X-Att-Deviceid",
}

// mobileAccepts are Accept header values only mobile browsers send.
var mobileAccepts = []string{
	"application/x-obml2d", "application/vnd.rim.html", "text/vnd.wap.wml", "application/vnd.wap.xhtml+xml",
}

// Agent answers questions about one user agent and its request headers.
type Agent struct {
	raw     string
	ua      string
	subj    subject
	headers http.Header

	// Results are computed on first use and kept: they never change.
	mobileOnce sync.Once
	mobile     bool
	tabletOnce sync.Once
	tablet     bool
	robotOnce  sync.Once
	robot      string
}

// Option customizes [New].
type Option func(*Agent)

// WithHeaders sets the request headers: Accept (mobile browsers),
// Accept-Language (see [Agent.Languages]), the CloudFront viewer headers and the
// gateway headers Mobile Detect checks. Keys may be in any case.
func WithHeaders(h http.Header) Option {
	return func(a *Agent) {
		for k, values := range h {
			for _, v := range values {
				a.headers.Add(k, v)
			}
		}
	}
}

// WithHeader adds one request header.
func WithHeader(key, value string) Option {
	return func(a *Agent) { a.headers.Add(key, value) }
}

// New returns an Agent for a user agent string. When it is empty, the first
// non-empty alternative header (X-Device-User-Agent, X-Operamini-Phone-UA, ...)
// given through [WithHeaders] is used, as Mobile Detect does.
func New(userAgent string, opts ...Option) *Agent {
	a := &Agent{headers: http.Header{}}
	for _, opt := range opts {
		opt(a)
	}

	userAgent = strings.TrimSpace(userAgent)
	if userAgent == "" {
		var parts []string
		for _, h := range uaHeaders {
			if v := strings.TrimSpace(a.headers.Get(h)); v != "" {
				parts = append(parts, v)
			}
		}
		userAgent = strings.Join(parts, " ")
	}
	a.raw = userAgent
	a.ua = userAgent
	if len(a.ua) > MaxUserAgentLength {
		a.ua = a.ua[:MaxUserAgentLength]
	}
	a.subj = newSubject(a.ua)

	return a
}

// FromRequest returns the Agent of an HTTP request: its User-Agent and headers.
// A nil request gives an Agent with an empty user agent.
func FromRequest(r *http.Request) *Agent {
	if r == nil {
		return New("")
	}

	return New(r.UserAgent(), WithHeaders(r.Header))
}

// FromHeaders returns the Agent for a header set, using its User-Agent.
func FromHeaders(h http.Header) *Agent {
	return New(h.Get("User-Agent"), WithHeaders(h))
}

// UserAgent returns the user agent string.
func (a *Agent) UserAgent() string { return a.raw }

// Header returns a request header the Agent was created with.
func (a *Agent) Header(name string) string { return a.headers.Get(name) }

// Browser returns the browser name (Chrome, Firefox, Safari, Edge, Opera, IE,
// ...), or "" when it is unknown.
func (a *Agent) Browser() string {
	initRules()

	return firstKey(browserRules, a.subj)
}

// Platform returns the operating system name (Windows, OS X, iOS, AndroidOS,
// Ubuntu, Linux, ChromeOS, ...), or "" when it is unknown.
func (a *Agent) Platform() string {
	initRules()

	return firstKey(platformRules, a.subj)
}

// Device returns the device name (iPhone, Nexus, SamsungTablet, Macintosh, ...),
// or "" when it is unknown. Like the PHP package it also answers utility names
// such as "WebKit" or "Bot" for clients that match no device.
func (a *Agent) Device() string {
	initRules()

	return firstKey(deviceRules, a.subj)
}

// Robot returns the name of the robot (Googlebot, Bingbot, ...), or "" when the
// user agent is not a robot. The name is the matched signature with its first
// letter upper-cased.
func (a *Agent) Robot() string {
	a.robotOnce.Do(func() {
		if m := crawlerMatch(a.raw); m != "" {
			a.robot = ucfirst(m)
		}
	})

	return a.robot
}

// IsRobot reports whether the user agent is a crawler or other automated client.
func (a *Agent) IsRobot() bool { return a.Robot() != "" }

func (a *Agent) cloudFront() bool { return a.raw == "Amazon CloudFront" }

func (a *Agent) cloudFrontViewer(name string) (value string, ok bool) {
	if !a.cloudFront() {
		return "", false
	}
	v := a.headers.Values(name)
	if len(v) == 0 {
		return "", false
	}

	return v[0], true
}

// IsMobile reports whether the client is a phone or a tablet.
func (a *Agent) IsMobile() bool {
	a.mobileOnce.Do(func() {
		initRules()
		if v, ok := a.cloudFrontViewer("Cloudfront-Is-Mobile-Viewer"); ok && v == "true" {
			a.mobile = true
		} else {
			a.mobile = a.mobileHeaders() || matchAny(mobileRules, a.subj)
		}
	})

	return a.mobile
}

// IsTablet reports whether the client is a tablet.
func (a *Agent) IsTablet() bool {
	a.tabletOnce.Do(func() {
		initRules()
		if v, ok := a.cloudFrontViewer("Cloudfront-Is-Tablet-Viewer"); ok && v == "true" {
			a.tablet = true
		} else {
			a.tablet = matchAny(tabletRules, a.subj)
		}
	})

	return a.tablet
}

// IsPhone reports whether the client is a phone: mobile but not a tablet.
func (a *Agent) IsPhone() bool { return a.IsMobile() && !a.IsTablet() }

// IsDesktop reports whether the client is a desktop: not mobile, not a tablet
// and not a robot. Behind Amazon CloudFront the Cloudfront-Is-Desktop-Viewer
// header decides.
func (a *Agent) IsDesktop() bool {
	if v, ok := a.cloudFrontViewer("Cloudfront-Is-Desktop-Viewer"); ok {
		return v == "true"
	}

	return !a.IsMobile() && !a.IsTablet() && !a.IsRobot()
}

// DeviceType returns "desktop", "phone", "tablet", "robot" or "other".
func (a *Agent) DeviceType() DeviceType {
	switch {
	case a.IsDesktop():
		return DeviceDesktop
	case a.IsPhone():
		return DevicePhone
	case a.IsTablet():
		return DeviceTablet
	case a.IsRobot():
		return DeviceRobot
	}

	return DeviceOther
}

// Is reports whether the user agent matches the rule with that name, ignoring
// case. Names are the ones Browser, Platform and Device return, plus the other
// rule names: Is("Windows"), Is("Firefox"), Is("iPhone"), Is("AndroidOS"). An
// unknown name is false. It is the equivalent of PHP's is() and magic isXxx()
// methods.
func (a *Agent) Is(name string) bool {
	initRules()
	r, ok := extendedByName[strings.ToLower(name)]

	return ok && r.match(a.subj)
}

// Match reports whether a regular expression matches the user agent. The
// expression is case-insensitive and its dot matches newlines, like Mobile
// Detect's match(). It uses Go's RE2 syntax, so it returns an error for an
// invalid expression or one that needs lookahead.
func (a *Agent) Match(pattern string) (bool, error) {
	re, err := regexp.Compile(`(?is)` + pattern)
	if err != nil {
		return false, err
	}

	return re.MatchString(a.ua), nil
}

// Version returns the version of a browser or platform, as the name Browser or
// Platform returned ("Chrome", "OS X", "AndroidOS", ...), or "" when the
// name has no version rule or the user agent carries no version. Underscores
// of Apple versions are kept ("10_6_8").
func (a *Agent) Version(name string) string {
	initRules()
	for _, re := range versionRules[name] {
		if m := re.FindStringSubmatch(a.ua); len(m) > 1 && m[1] != "" {
			return m[1]
		}
	}

	return ""
}

// VersionFloat is [Agent.Version] as a number the way Mobile Detect prepares
// it: underscores become dots and only the first dot is kept, so "10_6_8"
// gives 10.68. It returns 0 when there is no version.
func (a *Agent) VersionFloat(name string) float64 {
	v := a.Version(name)
	if v == "" {
		return 0
	}
	parts := strings.Split(strings.ReplaceAll(v, "_", "."), ".")
	s := parts[0]
	if len(parts) > 1 {
		s += "." + strings.Join(parts[1:], "")
	}
	// Keep the leading numeric part, like PHP's float cast.
	end := 0
	seenDot := false
	for end < len(s) {
		c := s[end]
		if c >= '0' && c <= '9' {
			end++
		} else if c == '.' && !seenDot {
			seenDot = true
			end++
		} else {
			break
		}
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(s[:end], "."), 64)
	if err != nil {
		return 0
	}

	return f
}

// Languages returns the Accept-Language languages, lower-cased and sorted by
// quality (highest first, ties in header order). It is empty without the header.
func (a *Agent) Languages() []string {
	return ParseAcceptLanguage(a.headers.Get("Accept-Language"))
}

func (a *Agent) mobileHeaders() bool {
	accept := strings.ToLower(a.headers.Get("Accept"))
	for _, m := range mobileAccepts {
		if strings.Contains(accept, m) {
			return true
		}
	}
	for _, h := range mobileHeaders {
		if len(a.headers.Values(h)) > 0 {
			return true
		}
	}

	return strings.EqualFold(strings.TrimSpace(a.headers.Get("Ua-Cpu")), "ARM")
}

// Info is a snapshot of everything an Agent can tell, for logging or JSON.
type Info struct {
	UserAgent       string     `json:"user_agent"`
	Browser         string     `json:"browser,omitempty"`
	BrowserVersion  string     `json:"browser_version,omitempty"`
	Platform        string     `json:"platform,omitempty"`
	PlatformVersion string     `json:"platform_version,omitempty"`
	Device          string     `json:"device,omitempty"`
	DeviceType      DeviceType `json:"device_type"`
	Robot           string     `json:"robot,omitempty"`
	IsRobot         bool       `json:"is_robot"`
	IsMobile        bool       `json:"is_mobile"`
	IsTablet        bool       `json:"is_tablet"`
	IsPhone         bool       `json:"is_phone"`
	IsDesktop       bool       `json:"is_desktop"`
	Languages       []string   `json:"languages,omitempty"`
}

// Parse returns every answer of the Agent in one value.
func (a *Agent) Parse() Info {
	browser, platform := a.Browser(), a.Platform()
	robot := a.Robot()

	return Info{
		UserAgent:       a.raw,
		Browser:         browser,
		BrowserVersion:  a.Version(browser),
		Platform:        platform,
		PlatformVersion: a.Version(platform),
		Device:          a.Device(),
		DeviceType:      a.DeviceType(),
		Robot:           robot,
		IsRobot:         robot != "",
		IsMobile:        a.IsMobile(),
		IsTablet:        a.IsTablet(),
		IsPhone:         a.IsPhone(),
		IsDesktop:       a.IsDesktop(),
		Languages:       a.Languages(),
	}
}
