package mollie

import "encoding/json"

// marshalWithExtra marshals v (an alias type without methods) and merges extra into the object, so
// fields Mollie accepts but the struct does not model can still be sent.
func marshalWithExtra(v any, extra map[string]any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil || len(extra) == 0 {
		return raw, err
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	for k, val := range extra {
		if _, set := obj[k]; !set {
			obj[k] = val
		}
	}

	return json.Marshal(obj)
}

// CreatePayment is the body of POST /v2/payments. https://docs.mollie.com/reference/create-payment
// Fields left empty are not sent; Extra carries anything else Mollie accepts (captureDelay, lines,
// billingAddress ...).
type CreatePayment struct {
	Amount         *Amount        `json:"amount,omitempty"`
	Description    string         `json:"description,omitempty"`
	RedirectURL    string         `json:"redirectUrl,omitempty"`
	CancelURL      string         `json:"cancelUrl,omitempty"`
	WebhookURL     string         `json:"webhookUrl,omitempty"`
	Method         any            `json:"method,omitempty"`
	Locale         string         `json:"locale,omitempty"`
	Metadata       any            `json:"metadata,omitempty"`
	CustomerID     string         `json:"customerId,omitempty"`
	SequenceType   string         `json:"sequenceType,omitempty"`
	MandateID      string         `json:"mandateId,omitempty"`
	CaptureMode    string         `json:"captureMode,omitempty"`
	ApplicationFee map[string]any `json:"applicationFee,omitempty"`
	ProfileID      string         `json:"profileId,omitempty"`
	Testmode       *bool          `json:"testmode,omitempty"`
	Extra          map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreatePayment) MarshalJSON() ([]byte, error) {
	type plain CreatePayment

	return marshalWithExtra(plain(r), r.Extra)
}

// NewRecurringPayment returns a payment charged to a customer's mandate (no redirect needed).
func NewRecurringPayment(amount *Amount, description, customerID string) CreatePayment {
	return CreatePayment{Amount: amount, Description: description, CustomerID: customerID, SequenceType: "recurring"}
}

// CreateRefund is the body of POST /v2/payments/{id}/refunds. https://docs.mollie.com/reference/create-refund
type CreateRefund struct {
	Amount         *Amount        `json:"amount,omitempty"`
	Description    string         `json:"description,omitempty"`
	Metadata       any            `json:"metadata,omitempty"`
	ReverseRouting *bool          `json:"reverseRouting,omitempty"`
	Testmode       *bool          `json:"testmode,omitempty"`
	Extra          map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreateRefund) MarshalJSON() ([]byte, error) {
	type plain CreateRefund

	return marshalWithExtra(plain(r), r.Extra)
}

// CreateCustomer is the body of POST /v2/customers. https://docs.mollie.com/reference/create-customer
type CreateCustomer struct {
	Name     string         `json:"name,omitempty"`
	Email    string         `json:"email,omitempty"`
	Locale   string         `json:"locale,omitempty"`
	Metadata any            `json:"metadata,omitempty"`
	Testmode *bool          `json:"testmode,omitempty"`
	Extra    map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreateCustomer) MarshalJSON() ([]byte, error) {
	type plain CreateCustomer

	return marshalWithExtra(plain(r), r.Extra)
}

// CreateMandate is the body of POST /v2/customers/{id}/mandates. https://docs.mollie.com/reference/create-mandate
type CreateMandate struct {
	Method           string         `json:"method,omitempty"`
	ConsumerName     string         `json:"consumerName,omitempty"`
	ConsumerAccount  string         `json:"consumerAccount,omitempty"`
	ConsumerBic      string         `json:"consumerBic,omitempty"`
	SignatureDate    string         `json:"signatureDate,omitempty"`
	MandateReference string         `json:"mandateReference,omitempty"`
	Testmode         *bool          `json:"testmode,omitempty"`
	Extra            map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreateMandate) MarshalJSON() ([]byte, error) {
	type plain CreateMandate

	return marshalWithExtra(plain(r), r.Extra)
}

// NewDirectDebitMandate returns a SEPA direct debit mandate.
func NewDirectDebitMandate(consumerName, consumerAccount string) CreateMandate {
	return CreateMandate{Method: "directdebit", ConsumerName: consumerName, ConsumerAccount: consumerAccount}
}

// CreateSubscription is the body of POST /v2/customers/{id}/subscriptions.
// https://docs.mollie.com/reference/create-subscription
type CreateSubscription struct {
	Amount         *Amount        `json:"amount,omitempty"`
	Interval       string         `json:"interval,omitempty"`
	Description    string         `json:"description,omitempty"`
	Times          *int           `json:"times,omitempty"`
	StartDate      string         `json:"startDate,omitempty"`
	Method         string         `json:"method,omitempty"`
	MandateID      string         `json:"mandateId,omitempty"`
	WebhookURL     string         `json:"webhookUrl,omitempty"`
	Metadata       any            `json:"metadata,omitempty"`
	ApplicationFee map[string]any `json:"applicationFee,omitempty"`
	ProfileID      string         `json:"profileId,omitempty"`
	Testmode       *bool          `json:"testmode,omitempty"`
	Extra          map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreateSubscription) MarshalJSON() ([]byte, error) {
	type plain CreateSubscription

	return marshalWithExtra(plain(r), r.Extra)
}

// CreateCapture is the body of POST /v2/payments/{id}/captures. https://docs.mollie.com/reference/create-capture
type CreateCapture struct {
	Amount      *Amount        `json:"amount,omitempty"`
	Description string         `json:"description,omitempty"`
	Metadata    any            `json:"metadata,omitempty"`
	Testmode    *bool          `json:"testmode,omitempty"`
	Extra       map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreateCapture) MarshalJSON() ([]byte, error) {
	type plain CreateCapture

	return marshalWithExtra(plain(r), r.Extra)
}

// CreatePaymentLink is the body of POST /v2/payment-links. https://docs.mollie.com/reference/create-payment-link
type CreatePaymentLink struct {
	Description string         `json:"description,omitempty"`
	Amount      *Amount        `json:"amount,omitempty"`
	RedirectURL string         `json:"redirectUrl,omitempty"`
	WebhookURL  string         `json:"webhookUrl,omitempty"`
	ExpiresAt   string         `json:"expiresAt,omitempty"`
	ProfileID   string         `json:"profileId,omitempty"`
	Testmode    *bool          `json:"testmode,omitempty"`
	Extra       map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreatePaymentLink) MarshalJSON() ([]byte, error) {
	type plain CreatePaymentLink

	return marshalWithExtra(plain(r), r.Extra)
}

// CreateWebhook is the body of POST /v2/webhooks. https://docs.mollie.com/reference/create-webhook
// EventTypes may hold "*" for all events that do not need explicit selection.
type CreateWebhook struct {
	Name       string         `json:"name,omitempty"`
	URL        string         `json:"url,omitempty"`
	EventTypes []string       `json:"eventTypes,omitempty"`
	Testmode   *bool          `json:"testmode,omitempty"`
	Extra      map[string]any `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r CreateWebhook) MarshalJSON() ([]byte, error) {
	type plain CreateWebhook

	return marshalWithExtra(plain(r), r.Extra)
}
