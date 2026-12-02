package twilio

import (
	"strings"
	"unicode/utf8"
)

// Limits checked locally before a request is made.
const (
	// MaxBodyChars is the longest text message body Twilio accepts.
	MaxBodyChars = 1600
	// MaxTwiMLChars is the longest inline TwiML Twilio accepts.
	MaxTwiMLChars = 4000
)

// Message is one text message: SMS, MMS, WhatsApp or a content template
// message. It covers the PHP package's TwilioSmsMessage, TwilioMmsMessage and
// TwilioContentTemplateMessage. The zero value of every optional field is
// "not set". A Message round-trips through JSON, so it can be queued.
type Message struct {
	// To is the recipient. The Laravel Go adapter fills it from the notifiable
	// when empty. Config.DebugTo replaces it.
	To string `json:"to,omitempty"`
	// Body is the text (Twilio "Body"), at most MaxBodyChars characters.
	Body string `json:"body,omitempty"`
	// From is the sender; it falls back to Config.From.
	From string `json:"from,omitempty"`
	// UseAlphanumericSender makes the message use Config.AlphanumericSender as sender.
	UseAlphanumericSender bool `json:"use_alphanumeric_sender,omitempty"`
	// WhatsApp adds the "whatsapp:" prefix to the recipient and the sender.
	WhatsApp bool `json:"whatsapp,omitempty"`
	// MessagingServiceSID sends through a Messaging Service (MG...) instead of
	// a From number; it falls back to Config.MessagingServiceSID.
	MessagingServiceSID string `json:"messaging_service_sid,omitempty"`
	// MediaURLs are public URLs of media to attach (MMS), one MediaUrl each.
	MediaURLs []string `json:"media_urls,omitempty"`
	// ContentSID is the SID (HX...) of a Content Template.
	ContentSID string `json:"content_sid,omitempty"`
	// ContentVariables fill the placeholders of the Content Template. They are sent as JSON.
	ContentVariables map[string]string `json:"content_variables,omitempty"`
	// StatusCallback is the URL Twilio calls with delivery status updates.
	StatusCallback string `json:"status_callback,omitempty"`
	// ApplicationSID is the TwiML application whose status callback is used.
	ApplicationSID string `json:"application_sid,omitempty"`
	// ForceDelivery is Twilio's ForceDelivery flag.
	ForceDelivery *bool `json:"force_delivery,omitempty"`
	// ProvideFeedback is Twilio's ProvideFeedback flag.
	ProvideFeedback *bool `json:"provide_feedback,omitempty"`
	// SmartEncoded is Twilio's SmartEncoded flag.
	SmartEncoded *bool `json:"smart_encoded,omitempty"`
	// SendAsMMS is Twilio's SendAsMms flag.
	SendAsMMS *bool `json:"send_as_mms,omitempty"`
	// MaxPrice is the highest price in USD you accept for the message.
	MaxPrice *float64 `json:"max_price,omitempty"`
	// ValidityPeriod is how long, in seconds, Twilio tries to deliver.
	ValidityPeriod *int `json:"validity_period,omitempty"`
	// Attempt is Twilio's Attempt counter.
	Attempt *int `json:"attempt,omitempty"`
	// ContentRetention is Twilio's ContentRetention value ("retain" or "discard").
	ContentRetention string `json:"content_retention,omitempty"`
	// AddressRetention is Twilio's AddressRetention value ("retain" or "obfuscate").
	AddressRetention string `json:"address_retention,omitempty"`
	// PersistentAction lists Twilio PersistentAction values, one each.
	PersistentAction []string `json:"persistent_action,omitempty"`
	// ScheduleType is Twilio's ScheduleType ("fixed").
	ScheduleType string `json:"schedule_type,omitempty"`
	// SendAt is the ISO 8601 time to send a scheduled message.
	SendAt string `json:"send_at,omitempty"`
	// RiskCheck is Twilio's RiskCheck value ("enable" or "disable").
	RiskCheck string `json:"risk_check,omitempty"`
}

// Validate reports a message that cannot be sent: ErrEmptyMessage when there is
// no body, media URL or content SID, ErrMessageTooLong when the body exceeds
// MaxBodyChars.
func (m Message) Validate() error {
	if strings.TrimSpace(m.Body) == "" && len(m.MediaURLs) == 0 && m.ContentSID == "" {
		return ErrEmptyMessage
	}
	if utf8.RuneCountInString(m.Body) > MaxBodyChars {
		return ErrMessageTooLong
	}

	return nil
}

// CallMessage is one voice call (the PHP package's TwilioCallMessage). It
// round-trips through JSON.
type CallMessage struct {
	// To is the recipient. The Laravel Go adapter fills it from the notifiable
	// when empty. Config.DebugTo replaces it.
	To string `json:"to,omitempty"`
	// URL is the TwiML URL Twilio fetches when the call is answered.
	URL string `json:"url,omitempty"`
	// TwiML is inline TwiML, at most MaxTwiMLChars characters. See Say.
	TwiML string `json:"twiml,omitempty"`
	// From is the caller number; it falls back to Config.From.
	From string `json:"from,omitempty"`
	// ApplicationSID is a TwiML application to run instead of URL.
	ApplicationSID string `json:"application_sid,omitempty"`
	// Method is the HTTP method used to fetch URL (GET or POST).
	Method string `json:"method,omitempty"`
	// StatusCallback is the URL Twilio calls with call status updates.
	StatusCallback string `json:"status_callback,omitempty"`
	// StatusCallbackMethod is the HTTP method for StatusCallback.
	StatusCallbackMethod string `json:"status_callback_method,omitempty"`
	// FallbackURL is fetched when URL fails.
	FallbackURL string `json:"fallback_url,omitempty"`
	// FallbackMethod is the HTTP method for FallbackURL.
	FallbackMethod string `json:"fallback_method,omitempty"`
}

// Say returns a call that reads text aloud, as inline TwiML with the text
// XML-escaped.
func Say(text string) CallMessage {
	return CallMessage{TwiML: "<Response><Say>" + escapeXML(text) + "</Say></Response>"}
}

// Validate reports a call that cannot be placed: ErrMissingTwiML when it has no
// URL, TwiML or application SID, ErrTwiMLTooLong when the TwiML exceeds
// MaxTwiMLChars.
func (c CallMessage) Validate() error {
	if strings.TrimSpace(c.URL) == "" && strings.TrimSpace(c.TwiML) == "" && strings.TrimSpace(c.ApplicationSID) == "" {
		return ErrMissingTwiML
	}
	if utf8.RuneCountInString(c.TwiML) > MaxTwiMLChars {
		return ErrTwiMLTooLong
	}

	return nil
}

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")

func escapeXML(text string) string { return xmlEscaper.Replace(text) }
