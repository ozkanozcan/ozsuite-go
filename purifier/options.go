package purifier

import "strings"

// Mode says what happens to markup that a profile does not allow.
type Mode uint8

// Modes.
const (
	// ModeStrip removes a disallowed tag and keeps its text. Scripts, styles
	// and other containers of code or foreign markup are removed together
	// with their content. It is the zero value.
	ModeStrip Mode = iota
	// ModeEscape shows a disallowed tag as visible text: <blink> becomes
	// &lt;blink&gt;.
	ModeEscape
)

// String returns the lowercase name used in configuration.
func (m Mode) String() string {
	if m == ModeEscape {
		return "escape"
	}

	return "strip"
}

// ParseMode parses "strip" or "escape" (case and surrounding space are
// ignored). Other text returns an *OptionError.
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "strip":
		return ModeStrip, nil
	case "escape":
		return ModeEscape, nil
	}

	return ModeStrip, &OptionError{Kind: "mode", Value: s}
}

// Target says what happens to the target attribute of links.
type Target uint8

// Targets.
const (
	// TargetStrip removes target from every link. It is the zero value.
	TargetStrip Target = iota
	// TargetKeep keeps target="_blank" and target="_self" as the author wrote
	// them; other values are removed.
	TargetKeep
	// TargetBlank adds target="_blank" to every absolute link (a link with a
	// host). Relative links are same-site and keep the current tab.
	TargetBlank
)

// String returns the lowercase name used in configuration.
func (t Target) String() string {
	switch t {
	case TargetKeep:
		return "keep"
	case TargetBlank:
		return "blank"
	}

	return "strip"
}

// ParseTarget parses "strip", "keep" or "blank". Other text returns an
// *OptionError.
func ParseTarget(s string) (Target, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "strip":
		return TargetStrip, nil
	case "keep":
		return TargetKeep, nil
	case "blank":
		return TargetBlank, nil
	}

	return TargetStrip, &OptionError{Kind: "target", Value: s}
}
