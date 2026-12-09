package webpush

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// DefaultTTL is how long, in seconds, a push service keeps an undelivered
// message by default: four weeks, as in the PHP library.
const DefaultTTL = 2419200

// Urgency is the Urgency header of RFC 8030 section 5.3.
type Urgency string

// The urgencies of RFC 8030.
const (
	UrgencyVeryLow Urgency = "very-low"
	UrgencyLow     Urgency = "low"
	UrgencyNormal  Urgency = "normal"
	UrgencyHigh    Urgency = "high"
)

// Options are the delivery options of one message, the `options` of the PHP
// messages: TTL, urgency, topic and content type.
type Options struct {
	// TTL is how many seconds the push service keeps the message while the
	// browser is offline. Nil means DefaultTTL; 0 means deliver now or drop.
	TTL *int `json:"TTL,omitempty"`
	// Urgency hints how soon the message should be delivered. Empty sends no header.
	Urgency Urgency `json:"urgency,omitempty"`
	// Topic replaces an undelivered message with the same topic: at most 32
	// characters of the base64url alphabet. Empty sends no header.
	Topic string `json:"topic,omitempty"`
	// ContentType is the Content-Type of an encrypted body. Empty means
	// application/octet-stream, the PHP library's default.
	ContentType string `json:"contentType,omitempty"`
}

// Validate checks the TTL, the urgency and the topic. Errors wrap ErrInvalidOptions.
func (o Options) Validate() error {
	if o.TTL != nil && *o.TTL < 0 {
		return fmt.Errorf("%w: TTL must not be negative", ErrInvalidOptions)
	}
	switch o.Urgency {
	case "", UrgencyVeryLow, UrgencyLow, UrgencyNormal, UrgencyHigh:
	default:
		return fmt.Errorf("%w: urgency must be very-low, low, normal or high, got %q", ErrInvalidOptions, o.Urgency)
	}
	if len(o.Topic) > 32 || strings.ContainsFunc(o.Topic, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) {
		return fmt.Errorf("%w: a topic is at most 32 characters of A-Z, a-z, 0-9, - and _", ErrInvalidOptions)
	}

	return nil
}

func (o Options) ttl() int {
	if o.TTL == nil {
		return DefaultTTL
	}

	return *o.TTL
}

// Payload is a message the client can send: [Message] and [DeclarativeMessage].
type Payload interface {
	// Payload returns the JSON body that is encrypted for the browser.
	Payload() ([]byte, error)
	// PushOptions returns the delivery options.
	PushOptions() Options
}

// Action is a notification action button.
type Action struct {
	Title  string `json:"title"`
	Action string `json:"action"`
	Icon   string `json:"icon,omitempty"`
}

// Message is a notification for a service worker that shows it with
// registration.showNotification (WebPushMessage in the PHP package). Its
// [Message.Payload] has the same JSON shape as the PHP toArray(), so the same
// service worker works with both. Build one with [NewMessage] and the With
// methods; it round-trips through JSON, so it can be queued.
type Message struct {
	Title              string   `json:"title,omitempty"`
	Actions            []Action `json:"actions,omitempty"`
	Badge              string   `json:"badge,omitempty"`
	Body               string   `json:"body,omitempty"`
	Dir                string   `json:"dir,omitempty"`
	Icon               string   `json:"icon,omitempty"`
	Image              string   `json:"image,omitempty"`
	Lang               string   `json:"lang,omitempty"`
	Renotify           bool     `json:"renotify,omitempty"`
	RequireInteraction bool     `json:"requireInteraction,omitempty"`
	Tag                string   `json:"tag,omitempty"`
	Vibrate            []int    `json:"vibrate,omitempty"`
	// Data is any JSON value the service worker reads from event.data.
	Data any `json:"data,omitempty"`
	// Options are the delivery options. They are not part of the payload.
	Options Options `json:"options,omitzero"`
}

// NewMessage returns an empty message to chain With methods on.
func NewMessage() Message { return Message{} }

// WithTitle sets the title.
func (m Message) WithTitle(title string) Message { m.Title = title; return m }

// WithBody sets the body text.
func (m Message) WithBody(body string) Message { m.Body = body; return m }

// WithIcon sets the icon URL.
func (m Message) WithIcon(url string) Message { m.Icon = url; return m }

// WithBadge sets the badge URL.
func (m Message) WithBadge(url string) Message { m.Badge = url; return m }

// WithImage sets the image URL.
func (m Message) WithImage(url string) Message { m.Image = url; return m }

// WithAction adds an action button, with an optional icon URL.
func (m Message) WithAction(title, action string, icon ...string) Message {
	a := Action{Title: title, Action: action}
	if len(icon) > 0 {
		a.Icon = icon[0]
	}
	m.Actions = append(m.Actions[:len(m.Actions):len(m.Actions)], a)

	return m
}

// WithData sets the data the service worker receives.
func (m Message) WithData(data any) Message { m.Data = data; return m }

// WithDir sets the text direction: auto, ltr or rtl.
func (m Message) WithDir(dir string) Message { m.Dir = dir; return m }

// WithLang sets the language tag, such as en-US.
func (m Message) WithLang(lang string) Message { m.Lang = lang; return m }

// WithRenotify sets whether a notification replacing one with the same tag alerts again.
func (m Message) WithRenotify(renotify bool) Message { m.Renotify = renotify; return m }

// WithRequireInteraction sets whether the notification stays until the user acts on it.
func (m Message) WithRequireInteraction(require bool) Message {
	m.RequireInteraction = require
	return m
}

// WithTag sets the tag that groups and replaces notifications.
func (m Message) WithTag(tag string) Message { m.Tag = tag; return m }

// WithVibrate sets the vibration pattern in milliseconds.
func (m Message) WithVibrate(pattern ...int) Message { m.Vibrate = pattern; return m }

// WithOptions replaces the delivery options (options() in PHP).
func (m Message) WithOptions(o Options) Message { m.Options = o; return m }

// WithTTL sets how many seconds the push service keeps the message.
func (m Message) WithTTL(seconds int) Message { m.Options.TTL = &seconds; return m }

// WithUrgency sets the urgency.
func (m Message) WithUrgency(u Urgency) Message { m.Options.Urgency = u; return m }

// WithTopic sets the topic.
func (m Message) WithTopic(topic string) Message { m.Options.Topic = topic; return m }

// PushOptions returns the delivery options.
func (m Message) PushOptions() Options { return m.Options }

// Payload returns the JSON the service worker receives: the set fields
// without the options, like PHP's array_filter(get_object_vars()). False,
// zero, empty and null values are left out, so WithRenotify(false) sends nothing.
func (m Message) Payload() ([]byte, error) {
	m.Options = Options{}
	if isEmpty(m.Data) {
		m.Data = nil
	}

	return json.Marshal(m)
}

// Validate checks the options and that the payload fits one record.
func (m Message) Validate() error { return validatePayload(m) }

// DeclarativeAction is an action button of a declarative message: it opens
// Navigate when clicked.
type DeclarativeAction struct {
	Title    string `json:"title"`
	Action   string `json:"action"`
	Navigate string `json:"navigate"`
	Icon     string `json:"icon,omitempty"`
}

// DeclarativeMessage is a Declarative Web Push message, which a browser can
// show without a service worker (DeclarativeWebPushMessage in the PHP
// package). Its payload is {"web_push": 8030, "notification": {...}} with an
// optional "mutable". Title and Navigate are required. The content type is
// application/json unless the options set another, as in the PHP package.
type DeclarativeMessage struct {
	Title   string              `json:"title,omitempty"`
	Actions []DeclarativeAction `json:"actions,omitempty"`
	Badge   string              `json:"badge,omitempty"`
	Body    string              `json:"body,omitempty"`
	Dir     string              `json:"dir,omitempty"`
	Icon    string              `json:"icon,omitempty"`
	Image   string              `json:"image,omitempty"`
	Lang    string              `json:"lang,omitempty"`
	// Mutable lets a service worker change the notification before it is shown.
	Mutable            *bool  `json:"mutable,omitempty"`
	Navigate           string `json:"navigate,omitempty"`
	Renotify           bool   `json:"renotify,omitempty"`
	RequireInteraction bool   `json:"requireInteraction,omitempty"`
	Silent             bool   `json:"silent,omitempty"`
	Tag                string `json:"tag,omitempty"`
	// Timestamp is the notification time in milliseconds since the Unix epoch.
	Timestamp int64 `json:"timestamp,omitempty"`
	Vibrate   []int `json:"vibrate,omitempty"`
	Data      any   `json:"data,omitempty"`
	// Options are the delivery options. They are not part of the payload.
	Options Options `json:"options,omitzero"`
}

// DeclarativeContentType is the content type the PHP package sends
// declarative messages with by default.
const DeclarativeContentType = "application/json"

// DeclarativeMagic is the value of the web_push member that marks a
// declarative message.
const DeclarativeMagic = 8030

// NewDeclarativeMessage returns an empty declarative message.
func NewDeclarativeMessage() DeclarativeMessage { return DeclarativeMessage{} }

// WithTitle sets the title (required).
func (m DeclarativeMessage) WithTitle(title string) DeclarativeMessage { m.Title = title; return m }

// WithBody sets the body text.
func (m DeclarativeMessage) WithBody(body string) DeclarativeMessage { m.Body = body; return m }

// WithIcon sets the icon URL.
func (m DeclarativeMessage) WithIcon(url string) DeclarativeMessage { m.Icon = url; return m }

// WithBadge sets the badge URL.
func (m DeclarativeMessage) WithBadge(url string) DeclarativeMessage { m.Badge = url; return m }

// WithImage sets the image URL.
func (m DeclarativeMessage) WithImage(url string) DeclarativeMessage { m.Image = url; return m }

// WithAction adds an action button that opens navigate, with an optional icon URL.
func (m DeclarativeMessage) WithAction(title, action, navigate string, icon ...string) DeclarativeMessage {
	a := DeclarativeAction{Title: title, Action: action, Navigate: navigate}
	if len(icon) > 0 {
		a.Icon = icon[0]
	}
	m.Actions = append(m.Actions[:len(m.Actions):len(m.Actions)], a)

	return m
}

// WithNavigate sets the URL opened when the notification is clicked (required).
func (m DeclarativeMessage) WithNavigate(url string) DeclarativeMessage { m.Navigate = url; return m }

// WithData sets the data a service worker receives.
func (m DeclarativeMessage) WithData(data any) DeclarativeMessage { m.Data = data; return m }

// WithDir sets the text direction: auto, ltr or rtl.
func (m DeclarativeMessage) WithDir(dir string) DeclarativeMessage { m.Dir = dir; return m }

// WithLang sets the language tag.
func (m DeclarativeMessage) WithLang(lang string) DeclarativeMessage { m.Lang = lang; return m }

// WithMutable sets whether a service worker may change the notification.
func (m DeclarativeMessage) WithMutable(mutable bool) DeclarativeMessage {
	m.Mutable = &mutable
	return m
}

// WithRenotify sets whether a replacing notification alerts again.
func (m DeclarativeMessage) WithRenotify(renotify bool) DeclarativeMessage {
	m.Renotify = renotify
	return m
}

// WithRequireInteraction sets whether the notification stays until the user acts on it.
func (m DeclarativeMessage) WithRequireInteraction(require bool) DeclarativeMessage {
	m.RequireInteraction = require
	return m
}

// WithSilent sets whether the notification is shown without sound or vibration.
func (m DeclarativeMessage) WithSilent(silent bool) DeclarativeMessage { m.Silent = silent; return m }

// WithTag sets the tag.
func (m DeclarativeMessage) WithTag(tag string) DeclarativeMessage { m.Tag = tag; return m }

// WithTimestamp sets the notification time in milliseconds since the Unix epoch.
func (m DeclarativeMessage) WithTimestamp(ms int64) DeclarativeMessage { m.Timestamp = ms; return m }

// WithVibrate sets the vibration pattern in milliseconds.
func (m DeclarativeMessage) WithVibrate(pattern ...int) DeclarativeMessage {
	m.Vibrate = pattern
	return m
}

// WithOptions replaces the delivery options.
func (m DeclarativeMessage) WithOptions(o Options) DeclarativeMessage { m.Options = o; return m }

// WithTTL sets how many seconds the push service keeps the message.
func (m DeclarativeMessage) WithTTL(seconds int) DeclarativeMessage {
	m.Options.TTL = &seconds
	return m
}

// WithUrgency sets the urgency.
func (m DeclarativeMessage) WithUrgency(u Urgency) DeclarativeMessage {
	m.Options.Urgency = u
	return m
}

// WithTopic sets the topic.
func (m DeclarativeMessage) WithTopic(topic string) DeclarativeMessage {
	m.Options.Topic = topic
	return m
}

// PushOptions returns the delivery options, with the content type defaulting
// to DeclarativeContentType.
func (m DeclarativeMessage) PushOptions() Options {
	o := m.Options
	if o.ContentType == "" {
		o.ContentType = DeclarativeContentType
	}

	return o
}

// Payload returns {"web_push": 8030, "notification": {...}} plus "mutable"
// when it is set. It fails with ErrTitleRequired or ErrNavigateRequired.
func (m DeclarativeMessage) Payload() ([]byte, error) {
	if strings.TrimSpace(m.Title) == "" {
		return nil, ErrTitleRequired
	}
	if strings.TrimSpace(m.Navigate) == "" {
		return nil, ErrNavigateRequired
	}

	mutable := m.Mutable
	m.Mutable, m.Options = nil, Options{}
	if isEmpty(m.Data) {
		m.Data = nil
	}

	return json.Marshal(struct {
		WebPush      int   `json:"web_push"`
		Notification any   `json:"notification"`
		Mutable      *bool `json:"mutable,omitempty"`
	}{
		WebPush:      DeclarativeMagic,
		Notification: m,
		Mutable:      mutable,
	})
}

// Validate checks the required fields, the options and the payload size.
func (m DeclarativeMessage) Validate() error { return validatePayload(m) }

func validatePayload(p Payload) error {
	if err := p.PushOptions().Validate(); err != nil {
		return err
	}
	body, err := p.Payload()
	if err != nil {
		return err
	}
	if len(body) > MaxPayloadLength {
		return fmt.Errorf("%w (the message is %d bytes)", ErrPayloadTooLarge, len(body))
	}

	return nil
}

// isEmpty reports the values PHP's array_filter drops: null, false, 0, "",
// "0" and empty arrays.
func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String:
		return rv.String() == "" || rv.String() == "0"
	case reflect.Slice, reflect.Map, reflect.Array:
		return rv.Len() == 0
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	}

	return rv.IsZero()
}
