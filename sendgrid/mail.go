package sendgrid

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"strings"
)

// Address is an email address with an optional display name.
type Address struct {
	// Email is the address, such as "taylor@example.com".
	Email string `json:"email"`
	// Name is the optional display name.
	Name string `json:"name,omitempty"`
}

func (a Address) payload() map[string]any {
	entry := map[string]any{"email": a.Email}
	if a.Name != "" {
		entry["name"] = a.Name
	}

	return entry
}

// Attachment is a file attached to a mail, or an inline image.
type Attachment struct {
	// Content is the raw file content. It is base64 encoded for the request.
	Content []byte
	// Filename is the file name. Required.
	Filename string
	// Type is the MIME type, such as "application/pdf".
	Type string
	// ContentID makes the attachment inline (<img src="cid:...">) when set.
	ContentID string
}

func (a Attachment) payload() map[string]any {
	entry := map[string]any{
		"content":     base64.StdEncoding.EncodeToString(a.Content),
		"filename":    a.Filename,
		"disposition": "attachment",
	}
	if a.Type != "" {
		entry["type"] = a.Type
	}
	if a.ContentID != "" {
		entry["disposition"] = "inline"
		entry["content_id"] = a.ContentID
	}

	return entry
}

// Mail is one email for SendGrid's Mail Send API.
type Mail struct {
	// From is the sender. Required.
	From Address
	// ReplyTo lists reply-to addresses. One is sent as "reply_to", several as "reply_to_list".
	ReplyTo []Address
	// To lists the primary recipients. At least one is required.
	To []Address
	// CC lists carbon-copy recipients.
	CC []Address
	// BCC lists blind carbon-copy recipients.
	BCC []Address
	// Subject is the subject line.
	Subject string
	// Text is the plain-text body.
	Text string
	// HTML is the HTML body.
	HTML string
	// Attachments lists attached files and inline images.
	Attachments []Attachment
	// Headers are custom headers.
	Headers map[string]string
	// Tags are sent as "custom_args" entries, because SendGrid has no tags.
	Tags map[string]string
	// Options are the SendGrid-specific fields.
	Options Options
}

// Validate checks what SendGrid would refuse locally: the sender, at least
// one "to" recipient, a body or a template, and attachment fields. The
// returned errors are the package's sentinels.
func (m Mail) Validate() error {
	if strings.TrimSpace(m.From.Email) == "" {
		return ErrMissingFrom
	}
	if len(m.To) == 0 {
		return ErrMissingRecipient
	}
	if m.Text == "" && m.HTML == "" && m.Options.TemplateID == "" {
		return ErrMissingContent
	}
	for _, a := range m.Attachments {
		if len(a.Content) == 0 || a.Filename == "" {
			return ErrInvalidAttachment
		}
	}

	return nil
}

// Payload builds the JSON body for POST /v3/mail/send.
//
// Recipients are de-duplicated case-insensitively (to first, then cc, then
// bcc) because SendGrid rejects an address that appears twice in one
// personalization. The plain-text part always comes before the HTML part, as
// SendGrid requires. A template needs no body.
func (m Mail) Payload() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}

	opts := m.Options
	seen := map[string]bool{}
	personalization := map[string]any{}
	for _, group := range []struct {
		field string
		list  []Address
	}{{"to", m.To}, {"cc", m.CC}, {"bcc", m.BCC}} {
		var unique []any
		for _, a := range group.list {
			key := strings.ToLower(strings.TrimSpace(a.Email))
			if seen[key] {
				continue
			}
			seen[key] = true
			unique = append(unique, a.payload())
		}
		if len(unique) > 0 {
			personalization[group.field] = unique
		}
	}
	if len(opts.DynamicTemplateData) > 0 {
		personalization["dynamic_template_data"] = opts.DynamicTemplateData
	}

	body := map[string]any{
		"personalizations": []any{personalization},
		"from":             m.From.payload(),
	}

	switch len(m.ReplyTo) {
	case 0:
	case 1:
		body["reply_to"] = m.ReplyTo[0].payload()
	default:
		list := make([]any, len(m.ReplyTo))
		for i, a := range m.ReplyTo {
			list[i] = a.payload()
		}
		body["reply_to_list"] = list
	}

	if m.Subject != "" {
		body["subject"] = m.Subject
	}

	var content []any
	if m.Text != "" {
		content = append(content, map[string]any{"type": "text/plain", "value": m.Text})
	}
	if m.HTML != "" {
		content = append(content, map[string]any{"type": "text/html", "value": m.HTML})
	}
	if len(content) > 0 {
		body["content"] = content
	}

	if len(m.Attachments) > 0 {
		list := make([]any, len(m.Attachments))
		for i, a := range m.Attachments {
			list[i] = a.payload()
		}
		body["attachments"] = list
	}
	if len(m.Headers) > 0 {
		body["headers"] = m.Headers
	}

	customArgs := map[string]string{}
	maps.Copy(customArgs, m.Tags)
	maps.Copy(customArgs, opts.CustomArgs)
	if len(customArgs) > 0 {
		body["custom_args"] = customArgs
	}

	if len(opts.Categories) > 0 {
		body["categories"] = opts.Categories
	}
	if opts.TemplateID != "" {
		body["template_id"] = opts.TemplateID
	}
	if opts.SendAt != 0 {
		body["send_at"] = opts.SendAt
	}
	if opts.BatchID != "" {
		body["batch_id"] = opts.BatchID
	}
	if opts.ASM != nil {
		body["asm"] = opts.ASM
	}
	if opts.IPPoolName != "" {
		body["ip_pool_name"] = opts.IPPoolName
	}

	settings := map[string]any{}
	maps.Copy(settings, opts.MailSettings)
	if opts.Sandbox {
		settings["sandbox_mode"] = map[string]any{"enable": true}
	}
	if len(settings) > 0 {
		body["mail_settings"] = settings
	}
	if len(opts.TrackingSettings) > 0 {
		body["tracking_settings"] = opts.TrackingSettings
	}
	maps.Copy(body, opts.Extra)

	return json.Marshal(body)
}
