package flash

import (
	"fmt"
	"strings"
)

// Style is the CSS framework version the markup targets.
type Style string

const (
	// StyleBootstrap3 is the markup of the PHP package's views: close and
	// data-dismiss. It is the default.
	StyleBootstrap3 Style = "bootstrap3"
	// StyleBootstrap5 is the markup for Bootstrap 4 and 5: btn-close,
	// data-bs-dismiss and alert-dismissible.
	StyleBootstrap5 Style = "bootstrap5"
)

// ParseStyle parses a style name, case-insensitively. An empty name is
// [StyleBootstrap3]. An unknown one returns an error wrapping
// [ErrUnknownStyle].
func ParseStyle(name string) (Style, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", string(StyleBootstrap3):
		return StyleBootstrap3, nil
	case string(StyleBootstrap5):
		return StyleBootstrap5, nil
	default:
		return "", fmt.Errorf("%w [%s]: use bootstrap3 or bootstrap5", ErrUnknownStyle, name)
	}
}

// DefaultModalClass is the extra class of the overlay modal in the PHP view.
const DefaultModalClass = "flash-modal"

// HTMLOptions say how messages are rendered.
type HTMLOptions struct {
	// Style is the markup flavor. The zero value is [StyleBootstrap3].
	Style Style
	// ModalClass is the extra class of the overlay modal. Empty adds none.
	ModalClass string
}

// DefaultHTMLOptions returns Bootstrap 3 markup with the flash-modal class,
// what the PHP views print.
func DefaultHTMLOptions() HTMLOptions {
	return HTMLOptions{Style: StyleBootstrap3, ModalClass: DefaultModalClass}
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

// Escape escapes text for HTML content and double-quoted attributes.
func Escape(text string) string { return escaper.Replace(text) }

// Render renders messages one after the other, what @include('flash::message')
// prints. No messages give an empty string.
func Render(messages []Message, opts HTMLOptions) string {
	parts := make([]string, len(messages))
	for i, m := range messages {
		parts[i] = m.Render(opts)
	}

	return strings.Join(parts, "\n")
}

// Render returns the HTML of the message: an alert, or the modal for an
// overlay. The message, the title and the level are escaped, except a message
// marked with [Message.AsHTML].
func (m Message) Render(opts HTMLOptions) string {
	body := Escape(m.Message)
	if m.HTML {
		body = m.Message
	}

	if m.Overlay {
		return modal(Escape(m.OverlayTitle()), body, opts)
	}

	return alert(m, body, opts.Style)
}

func alert(m Message, body string, style Style) string {
	level := m.Level
	if level == "" {
		level = LevelInfo
	}
	bootstrap5 := style == StyleBootstrap5

	class := "alert alert-" + Escape(string(level))
	if m.Important {
		class += " alert-important"
		if bootstrap5 {
			class += " alert-dismissible fade show"
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<div class="%s" role="alert">`, class)
	if m.Important && !bootstrap5 {
		b.WriteString(`<button type="button" class="close" data-dismiss="alert" aria-hidden="true">&times;</button>`)
	}
	b.WriteString(body)
	if m.Important && bootstrap5 {
		b.WriteString(`<button type="button" class="btn-close" data-bs-dismiss="alert" aria-label="Close"></button>`)
	}
	b.WriteString("</div>")

	return b.String()
}

func modal(title, body string, opts HTMLOptions) string {
	class := ""
	if opts.ModalClass != "" {
		class = " " + Escape(opts.ModalClass)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<div id="flash-overlay-modal" class="modal fade%s"><div class="modal-dialog"><div class="modal-content">`, class)
	if opts.Style == StyleBootstrap5 {
		fmt.Fprintf(&b, `<div class="modal-header"><h5 class="modal-title">%s</h5><button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button></div>`, title)
		fmt.Fprintf(&b, `<div class="modal-body"><p>%s</p></div>`, body)
		b.WriteString(`<div class="modal-footer"><button type="button" class="btn btn-secondary" data-bs-dismiss="modal">Close</button></div>`)
	} else {
		fmt.Fprintf(&b, `<div class="modal-header"><button type="button" class="close" data-dismiss="modal" aria-hidden="true">&times;</button><h4 class="modal-title">%s</h4></div>`, title)
		fmt.Fprintf(&b, `<div class="modal-body"><p>%s</p></div>`, body)
		b.WriteString(`<div class="modal-footer"><button type="button" class="btn btn-default" data-dismiss="modal">Close</button></div>`)
	}
	b.WriteString("</div></div></div>")

	return b.String()
}
