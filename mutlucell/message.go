package mutlucell

import (
	"fmt"
	"strings"
	"time"
)

// MaxOriginatorChars is the longest originator (sender name) Mutlucell accepts.
const MaxOriginatorChars = 11

// Charset is the character set of a message, Mutlucell's charset attribute.
// It decides how many characters fit in one SMS, and so the price: 155 for
// CharsetDefault, 150 for CharsetTurkish and 65 for CharsetUnicode.
type Charset string

const (
	// CharsetTurkish sends charset="turkish" so Turkish characters arrive
	// intact. It is the default of this module.
	CharsetTurkish Charset = "turkish"
	// CharsetDefault sends no charset attribute: Mutlucell's default, where
	// Turkish characters are converted to their English look-alikes.
	CharsetDefault Charset = "default"
	// CharsetUnicode sends charset="unicode" for Russian, Arabic and other scripts.
	CharsetUnicode Charset = "unicode"
)

// ParseCharset reads turkish or tr, default, gsm, ascii or the empty string
// (all meaning CharsetDefault), and unicode, in any case. Other values return
// an error wrapping ErrInvalidCharset.
func ParseCharset(value string) (Charset, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "turkish", "tr":
		return CharsetTurkish, nil
	case "default", "gsm", "ascii", "":
		return CharsetDefault, nil
	case "unicode":
		return CharsetUnicode, nil
	}

	return "", fmt.Errorf("%w: %q", ErrInvalidCharset, value)
}

// attribute is the value of the charset attribute, empty when it is left out.
func (c Charset) attribute() string {
	switch c {
	case CharsetTurkish:
		return "turkish"
	case CharsetUnicode:
		return "unicode"
	}

	return ""
}

// Options are the settings shared by every message of one send request (one
// smspack). Zero fields fall back to the client's Config.
type Options struct {
	// Originator is the sender name (org), overriding Config.Originator.
	Originator string `json:"originator,omitempty"`
	// Charset overrides Config.Charset.
	Charset Charset `json:"charset,omitempty"`
	// StartAt schedules the send (tarih). It is converted to Turkey time
	// (UTC+3) and written as yyyy-MM-dd HH:mm, without seconds.
	StartAt time.Time `json:"start_at,omitzero"`
	// StopAt is the time after which undelivered messages stop being retried
	// (bitis); Mutlucell's default is 24 hours. Converted like StartAt.
	StopAt time.Time `json:"stop_at,omitzero"`
	// AppendUnsubscribeLink overrides Config.AppendUnsubscribeLink for this
	// request when it is not nil.
	AppendUnsubscribeLink *bool `json:"append_unsubscribe_link,omitempty"`
	// BrandCode is the IYS brand code (brandCode), overriding Config.BrandCode.
	BrandCode string `json:"brand_code,omitempty"`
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

// Validate checks what can be checked without the client: non-empty text, a
// known charset and a valid originator. It does not check the recipient.
func (m Message) Validate() error {
	if strings.TrimSpace(m.Text) == "" {
		return ErrEmptyMessage
	}

	return m.Options.validate()
}

func (o Options) validate() error {
	if o.Charset != "" {
		if _, err := ParseCharset(string(o.Charset)); err != nil {
			return err
		}
	}
	_, err := checkOriginator(o.Originator)

	return err
}

// Entry is one recipient and text of an N:N bulk send.
type Entry struct {
	// To is the recipient in any Turkish format.
	To string `json:"to"`
	// Text is the message body.
	Text string `json:"text"`
}

// checkOriginator trims an originator and checks it is at most 11 ASCII
// characters. An empty originator is valid and means none.
func checkOriginator(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if len([]rune(value)) > MaxOriginatorChars {
		return "", fmt.Errorf("%w: %q", ErrInvalidOriginator, value)
	}
	for _, r := range value {
		if r > 127 {
			return "", fmt.Errorf("%w: %q", ErrInvalidOriginator, value)
		}
	}

	return value, nil
}

// formatDate renders t as Mutlucell's yyyy-MM-dd HH:mm in Turkey local time.
// Turkey is UTC+3 all year, and a fixed zone avoids depending on the tz
// database. The documentation shows no seconds, so none are sent.
func formatDate(t time.Time) string {
	return t.In(time.FixedZone("TRT", 3*60*60)).Format("2006-01-02 15:04")
}
