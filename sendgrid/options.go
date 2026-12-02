package sendgrid

// ASM is the unsubscribe group setting ("asm") of a mail.
type ASM struct {
	// GroupID is the unsubscribe group id.
	GroupID int64 `json:"group_id"`
	// GroupsToDisplay are the groups shown on the unsubscribe preferences page.
	GroupsToDisplay []int64 `json:"groups_to_display,omitempty"`
}

// Options are the SendGrid-specific fields of one mail. Everything is
// optional; unset fields are left out of the request.
type Options struct {
	// TemplateID is a SendGrid template id. Ids starting with "d-" are dynamic templates.
	TemplateID string `json:"template_id,omitempty"`
	// DynamicTemplateData is the Handlebars data of a dynamic template
	// (personalizations[0].dynamic_template_data).
	DynamicTemplateData map[string]any `json:"dynamic_template_data,omitempty"`
	// Categories are the mail's categories (at most 10 of 255 characters).
	Categories []string `json:"categories,omitempty"`
	// CustomArgs are sent as "custom_args", merged with Mail.Tags (these win).
	CustomArgs map[string]string `json:"custom_args,omitempty"`
	// SendAt is a Unix timestamp to send at, up to 72 hours ahead. Zero means now.
	SendAt int64 `json:"send_at,omitempty"`
	// BatchID is a batch id from SendGrid's batch endpoint.
	BatchID string `json:"batch_id,omitempty"`
	// ASM is the unsubscribe group.
	ASM *ASM `json:"asm,omitempty"`
	// IPPoolName sends from this IP pool.
	IPPoolName string `json:"ip_pool_name,omitempty"`
	// MailSettings is the "mail_settings" object as SendGrid documents it.
	MailSettings map[string]any `json:"mail_settings,omitempty"`
	// TrackingSettings is the "tracking_settings" object as SendGrid documents it.
	TrackingSettings map[string]any `json:"tracking_settings,omitempty"`
	// Sandbox turns on SendGrid's sandbox mode: the request is validated but
	// nothing is delivered. It sets mail_settings.sandbox_mode.enable.
	Sandbox bool `json:"sandbox,omitempty"`
	// Extra holds any other top-level request fields. They override fields
	// this package builds.
	Extra map[string]any `json:"extra,omitempty"`
}
