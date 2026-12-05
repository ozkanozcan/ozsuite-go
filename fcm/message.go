package fcm

import "maps"

// Notification is the display part of a message.
type Notification struct {
	// Title is the notification title.
	Title string `json:"title,omitzero"`
	// Body is the notification body text.
	Body string `json:"body,omitzero"`
	// Image is the URL of an image to display.
	Image string `json:"image,omitzero"`
}

// IsEmpty reports whether title, body and image are all empty.
func (n Notification) IsEmpty() bool { return n == Notification{} }

// Payload returns the notification object of the request. Empty fields are left out.
func (n Notification) Payload() map[string]any {
	out := map[string]any{}
	for key, value := range map[string]string{"title": n.Title, "body": n.Body, "image": n.Image} {
		if value != "" {
			out[key] = value
		}
	}

	return out
}

// TargetKind says what a [Target] value is.
type TargetKind string

// The kinds of target.
const (
	// KindToken is a device registration token.
	KindToken TargetKind = "token"
	// KindTopic is a topic name, without the /topics/ prefix.
	KindTopic TargetKind = "topic"
	// KindCondition is a condition expression over topics, such as 'a' in topics && 'b' in topics.
	KindCondition TargetKind = "condition"
)

// Target is where one FCM message goes.
type Target struct {
	// Kind is the kind of Value.
	Kind TargetKind
	// Value is the token, topic or condition.
	Value string
}

// Message is one FCM message, the Go counterpart of the PHP FcmMessage.
//
// Android, APNS, Webpush and FCMOptions are free-form JSON sections, as in the
// PHP package's custom array, so every field the HTTP v1 API knows can be
// used. Custom holds any other top-level section and is merged last. A Message
// round-trips through JSON, so notifications that carry it can be queued.
type Message struct {
	// Name is the optional message name.
	Name string `json:"name,omitzero"`
	// Token is the target device registration token.
	Token string `json:"token,omitzero"`
	// Topic is the target topic.
	Topic string `json:"topic,omitzero"`
	// Condition is the target condition.
	Condition string `json:"condition,omitzero"`
	// Data is the data payload. FCM data values are strings.
	Data map[string]string `json:"data,omitzero"`
	// Notification is the display notification.
	Notification *Notification `json:"notification,omitzero"`
	// Android is the android section.
	Android map[string]any `json:"android,omitzero"`
	// APNS is the apns section.
	APNS map[string]any `json:"apns,omitzero"`
	// Webpush is the webpush section.
	Webpush map[string]any `json:"webpush,omitzero"`
	// FCMOptions is the fcm_options section.
	FCMOptions map[string]any `json:"fcm_options,omitzero"`
	// Custom holds other top-level sections. They win over the typed fields.
	Custom map[string]any `json:"custom,omitzero"`
	// Project names the Firebase project to send through. Empty means the
	// default project. The PHP package's usingClient() takes a client object;
	// the name stays serializable for queued deliveries.
	Project string `json:"project,omitzero"`
}

// NewMessage returns an empty message to chain With methods on.
func NewMessage() Message { return Message{} }

// WithName sets the message name.
func (m Message) WithName(name string) Message { m.Name = name; return m }

// WithToken sets the target device token.
func (m Message) WithToken(token string) Message { m.Token = token; return m }

// WithTopic sets the target topic.
func (m Message) WithTopic(topic string) Message { m.Topic = topic; return m }

// WithCondition sets the target condition.
func (m Message) WithCondition(condition string) Message { m.Condition = condition; return m }

// WithData replaces the data payload.
func (m Message) WithData(data map[string]string) Message { m.Data = maps.Clone(data); return m }

// WithNotification sets the display notification from a title and a body.
func (m Message) WithNotification(title, body string) Message {
	m.Notification = &Notification{Title: title, Body: body}

	return m
}

// WithImage sets the notification image, creating the notification when needed.
func (m Message) WithImage(url string) Message {
	n := Notification{}
	if m.Notification != nil {
		n = *m.Notification
	}
	n.Image = url
	m.Notification = &n

	return m
}

// WithAndroid sets the android section.
func (m Message) WithAndroid(options map[string]any) Message { m.Android = options; return m }

// WithAPNS sets the apns section (ios() in the PHP package).
func (m Message) WithAPNS(options map[string]any) Message { m.APNS = options; return m }

// WithWebpush sets the webpush section.
func (m Message) WithWebpush(options map[string]any) Message { m.Webpush = options; return m }

// WithFCMOptions sets the fcm_options section.
func (m Message) WithFCMOptions(options map[string]any) Message { m.FCMOptions = options; return m }

// WithCustom replaces the custom top-level sections.
func (m Message) WithCustom(sections map[string]any) Message {
	m.Custom = maps.Clone(sections)
	return m
}

// WithProject sends the message through a named project.
func (m Message) WithProject(name string) Message { m.Project = name; return m }

// Target returns the configured target: the token first, then the topic, then
// the condition. The second result is false when none is set.
func (m Message) Target() (Target, bool) {
	switch {
	case m.Token != "":
		return Target{Kind: KindToken, Value: m.Token}, true
	case m.Topic != "":
		return Target{Kind: KindTopic, Value: m.Topic}, true
	case m.Condition != "":
		return Target{Kind: KindCondition, Value: m.Condition}, true
	}

	return Target{}, false
}

// HasContent reports whether the message carries something to deliver: a
// notification, data or any non-empty section.
func (m Message) HasContent() bool {
	if m.Notification != nil && !m.Notification.IsEmpty() {
		return true
	}
	if len(m.Data) > 0 {
		return true
	}
	for _, section := range []map[string]any{m.Android, m.APNS, m.Webpush, m.FCMOptions} {
		if len(section) > 0 {
			return true
		}
	}
	for _, value := range m.Custom {
		if !isBlank(value) {
			return true
		}
	}

	return false
}

// Validate checks that the message has content. A target is not required,
// because the channels take it from the notifiable's route. The error wraps
// ErrEmptyMessage.
func (m Message) Validate() error {
	if !m.HasContent() {
		return ErrEmptyMessage
	}

	return nil
}

// AimedAt returns a copy aimed at exactly one target, clearing the other two.
func (m Message) AimedAt(target Target) Message {
	m.Token, m.Topic, m.Condition = "", "", ""
	switch target.Kind {
	case KindToken:
		m.Token = target.Value
	case KindTopic:
		m.Topic = target.Value
	case KindCondition:
		m.Condition = target.Value
	}

	return m
}

// Payload returns the message object of the request (toArray in PHP). Unset
// and empty fields are left out and the custom sections are merged last.
func (m Message) Payload() map[string]any {
	out := map[string]any{}
	for key, value := range map[string]string{"name": m.Name, "token": m.Token, "topic": m.Topic, "condition": m.Condition} {
		if value != "" {
			out[key] = value
		}
	}
	if len(m.Data) > 0 {
		out["data"] = m.Data
	}
	if m.Notification != nil && !m.Notification.IsEmpty() {
		out["notification"] = m.Notification.Payload()
	}
	for key, section := range map[string]map[string]any{
		"android": m.Android, "apns": m.APNS, "webpush": m.Webpush, "fcm_options": m.FCMOptions,
	} {
		if len(section) > 0 {
			out[key] = section
		}
	}
	for key, value := range m.Custom {
		if !isBlank(value) {
			out[key] = value
		}
	}

	return out
}

// isBlank is what PHP's array_filter would drop from a custom section: nil
// and empty values.
func isBlank(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}

	return false
}
