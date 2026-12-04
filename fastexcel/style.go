package fastexcel

// Style is the formatting of a cell or row. All fields are optional; the
// zero Style changes nothing. Styles apply to xlsx files; csv has no styles
// and the ods writer ignores them.
type Style struct {
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
	// FontName is the font family, such as "Arial".
	FontName string
	// FontSize is the size in points. 0 keeps the default (11).
	FontSize float64
	// FontColor is a hex color: "#FF0000", "FF0000" or "#F00".
	FontColor string
	// BackgroundColor is a hex fill color, same forms as FontColor.
	BackgroundColor string
	// Wrap wraps long text onto several lines.
	Wrap bool
	// HAlign is "left", "center", "right", "fill", "justify" or "" for the default.
	HAlign string
	// VAlign is "top", "center", "bottom", "justify" or "" for the default.
	VAlign string
	// NumberFormat is an Excel number format such as "0.00", "#,##0" or "dd/mm/yyyy".
	NumberFormat string
	// Border draws a thin border on all sides, in BorderColor (black when empty).
	Border      bool
	BorderColor string
}

// IsZero reports whether the style changes nothing.
func (s Style) IsZero() bool { return s == Style{} }

// DefaultFontSize is the xlsx default font size in points.
const DefaultFontSize = 11
