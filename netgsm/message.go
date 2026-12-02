package netgsm

import (
	"fmt"
	"strings"
	"time"
)

// MaxTextChars is a generous local ceiling on the text length. NetGSM refuses
// oversized texts with code 20; this only catches obviously broken input
// before a request is made.
const MaxTextChars = 1071

// Encoding is the character set of a message, NetGSM's encoding field.
type Encoding string

const (
	// EncodingTurkish sends encoding "TR" so Turkish characters arrive intact.
	// It is the default and changes how NetGSM counts SMS length and price.
	EncodingTurkish Encoding = "TR"
	// EncodingDefault sends no encoding field: the standard GSM alphabet,
	// where Turkish characters are replaced.
	EncodingDefault Encoding = "DEFAULT"
)

// ParseEncoding reads TR, TURKISH, DEFAULT, GSM or ASCII (any case). Other
// values, including the empty string, return an error wrapping ErrInvalidEncoding.
func ParseEncoding(value string) (Encoding, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "tr", "turkish":
		return EncodingTurkish, nil
	case "default", "gsm", "ascii":
		return EncodingDefault, nil
	}

	return "", fmt.Errorf("%w: %q", ErrInvalidEncoding, value)
}

// Options are the settings shared by every message of one send request. Zero
// fields fall back to the client's Config.
type Options struct {
	// Header is the sender name (msgheader), overriding Config.Header.
	Header string `json:"header,omitempty"`
	// Encoding overrides Config.Encoding.
	Encoding Encoding `json:"encoding,omitempty"`
	// StartAt schedules the send (startdate). It is converted to Turkey time (UTC+3).
	StartAt time.Time `json:"start_at,omitzero"`
	// StopAt is the latest delivery time (stopdate), converted to Turkey time.
	StopAt time.Time `json:"stop_at,omitzero"`
	// IYSFilter is the raw iysfilter value, overriding Config.IYSFilter.
	IYSFilter string `json:"iys_filter,omitempty"`
}

// Message is one SMS: text, an optional recipient and send Options. It
// round-trips through JSON, so it can be queued.
type Message struct {
	// Text is the message body. Required.
	Text string `json:"text"`
	// To is the recipient in any Turkish format. Client.Send requires it; the
	// Laravel Go channel uses it in preference to the notifiable's number.
	To string `json:"to,omitempty"`
	Options
}

// Validate checks what can be checked without the client: non-empty text
// within MaxTextChars and a known encoding. It does not check the recipient.
func (m Message) Validate() error {
	if strings.TrimSpace(m.Text) == "" {
		return ErrEmptyMessage
	}
	if len([]rune(m.Text)) > MaxTextChars {
		return fmt.Errorf("%w: at most %d characters", ErrMessageTooLong, MaxTextChars)
	}

	return m.Options.validate()
}

func (o Options) validate() error {
	if o.Encoding != "" {
		if _, err := ParseEncoding(string(o.Encoding)); err != nil {
			return err
		}
	}

	return nil
}

// Entry is one recipient and text of an N:N bulk send.
type Entry struct {
	// To is the recipient in any Turkish format.
	To string `json:"to"`
	// Text is the message body.
	Text string `json:"text"`
}

// formatDate renders t as NetGSM's ddMMyyyyHHmm in Turkey local time. Turkey
// is UTC+3 all year, and a fixed zone avoids depending on the tz database.
func formatDate(t time.Time) string {
	return t.In(time.FixedZone("TRT", 3*60*60)).Format("020120061504")
}
