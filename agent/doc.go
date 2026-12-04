// Package agent parses HTTP user agents: browser, platform, device, device type
// (desktop, phone, tablet, robot), versions, robots and accept languages.
//
// It is the framework-independent core of the Go port of jenssegers/agent,
// which is built on Mobile Detect and crawler-detect. Create an [Agent] with
// [New], [FromRequest] or [FromHeaders]:
//
//	a := agent.FromRequest(r)
//	if a.IsMobile() { ... }
//	fmt.Println(a.Browser(), a.Version(a.Browser()), a.Platform(), a.DeviceType())
//
// The detection rules are RE2 compatible reimplementations written for this
// package, so results match the PHP package for common user agents but not
// byte for byte for every rare device. An Agent is immutable and safe for
// concurrent use. It is a community package, not an official Laravel package.
package agent
