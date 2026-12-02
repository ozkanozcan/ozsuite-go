package iletimerkezi

import (
	"fmt"
	"strings"
	"time"
)

// IYSList is the İYS list a commercial message is checked against (iysList).
type IYSList string

const (
	// IYSIndividual is the BIREYSEL list, for individual recipients. It is the default.
	IYSIndividual IYSList = "BIREYSEL"
	// IYSTradesperson is the TACIR list, for tradesperson recipients.
	IYSTradesperson IYSList = "TACIR"
)

// ParseIYSList reads BIREYSEL, INDIVIDUAL, TACIR or TRADESPERSON (any case).
// Other values, including the empty string, return an error wrapping ErrInvalidIYSList.
func ParseIYSList(value string) (IYSList, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "bireysel", "individual":
		return IYSIndividual, nil
	case "tacir", "tradesperson":
		return IYSTradesperson, nil
	}

	return "", fmt.Errorf("%w: %q", ErrInvalidIYSList, value)
}

// Bool returns a pointer to v, for Options.IYS.
func Bool(v bool) *bool { return &v }

// Options are the settings shared by every message of one send request (one
// İleti Merkezi order). Zero fields fall back to the client's Config.
type Options struct {
	// Sender is the approved sender, overriding Config.Sender.
	Sender string `json:"sender,omitempty"`
	// SendAt schedules the send (sendDateTime), to the minute. It is converted
	// to Turkey time (UTC+3).
	SendAt time.Time `json:"send_at,omitzero"`
	// IYS turns the İYS consent check on or off for this request. Nil follows
	// Config.DisableIYS. Use Bool to set it.
	IYS *bool `json:"iys,omitempty"`
	// IYSList overrides Config.IYSList.
	IYSList IYSList `json:"iys_list,omitempty"`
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

// Validate checks what can be checked without the client: non-empty text and
// a known İYS list. It does not check the recipient. İleti Merkezi itself
// refuses oversized texts (code 453).
func (m Message) Validate() error {
	if strings.TrimSpace(m.Text) == "" {
		return ErrEmptyMessage
	}

	return m.Options.validate()
}

func (o Options) validate() error {
	if o.IYSList != "" {
		if _, err := ParseIYSList(string(o.IYSList)); err != nil {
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

// formatDate renders t as İleti Merkezi's dd/MM/yyyy HH:mm in Turkey local
// time. Turkey is UTC+3 all year, and a fixed zone avoids depending on the tz
// database.
func formatDate(t time.Time) string {
	return t.In(time.FixedZone("TRT", 3*60*60)).Format("02/01/2006 15:04")
}
