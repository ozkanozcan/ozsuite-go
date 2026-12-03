package paypal

import (
	"encoding/json"
)

// Link is a HATEOAS link of a PayPal object.
type Link struct {
	Href   string `json:"href"`
	Rel    string `json:"rel"`
	Method string `json:"method,omitempty"`
}

func findLink(links []Link, rels ...string) string {
	for _, rel := range rels {
		for _, link := range links {
			if link.Rel == rel {
				return link.Href
			}
		}
	}

	return ""
}

// marshalWithExtra marshals v (an alias type without MarshalJSON) and merges extra top-level fields,
// which never override a modeled field.
func marshalWithExtra(v any, extra Object) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil || len(extra) == 0 {
		return raw, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	for key, value := range extra {
		if _, taken := fields[key]; taken {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		fields[key] = encoded
	}

	return json.Marshal(fields)
}

// AmountWithBreakdown is an order amount, optionally with a breakdown (item_total, tax_total ...).
type AmountWithBreakdown struct {
	CurrencyCode string `json:"currency_code"`
	Value        string `json:"value"`
	Breakdown    Object `json:"breakdown,omitempty"`
}

// PurchaseUnitRequest is one purchase unit of an order request.
type PurchaseUnitRequest struct {
	Amount         AmountWithBreakdown `json:"amount"`
	ReferenceID    string              `json:"reference_id,omitempty"`
	Description    string              `json:"description,omitempty"`
	CustomID       string              `json:"custom_id,omitempty"`
	InvoiceID      string              `json:"invoice_id,omitempty"`
	SoftDescriptor string              `json:"soft_descriptor,omitempty"`
	Items          []Object            `json:"items,omitempty"`
	Shipping       Object              `json:"shipping,omitempty"`
	// Extra holds any other purchase unit field (payee, payment_instruction ...).
	Extra Object `json:"-"`
}

// NewPurchaseUnit returns a purchase unit for the amount.
func NewPurchaseUnit(amount Money) PurchaseUnitRequest {
	return PurchaseUnitRequest{Amount: AmountWithBreakdown{CurrencyCode: amount.CurrencyCode, Value: amount.Value}}
}

// MarshalJSON merges Extra into the object.
func (p PurchaseUnitRequest) MarshalJSON() ([]byte, error) {
	type plain PurchaseUnitRequest

	return marshalWithExtra(plain(p), p.Extra)
}

// CreateOrderRequest is the body of Orders v2 create.
type CreateOrderRequest struct {
	Intent        string                `json:"intent"`
	PurchaseUnits []PurchaseUnitRequest `json:"purchase_units"`
	PaymentSource Object                `json:"payment_source,omitempty"`
	// Extra holds any other order field (payer, application_context ...).
	Extra Object `json:"-"`
}

// NewCreateOrderRequest returns a request with the intent "CAPTURE" or "AUTHORIZE".
func NewCreateOrderRequest(intent string) *CreateOrderRequest {
	return &CreateOrderRequest{Intent: intent}
}

// CaptureOrderRequest returns a request with the CAPTURE intent.
func CaptureOrderRequest() *CreateOrderRequest { return NewCreateOrderRequest("CAPTURE") }

// AuthorizeOrderRequest returns a request with the AUTHORIZE intent.
func AuthorizeOrderRequest() *CreateOrderRequest { return NewCreateOrderRequest("AUTHORIZE") }

// AddPurchaseUnit appends a purchase unit and returns the request.
func (r *CreateOrderRequest) AddPurchaseUnit(unit PurchaseUnitRequest) *CreateOrderRequest {
	r.PurchaseUnits = append(r.PurchaseUnits, unit)

	return r
}

// MarshalJSON merges Extra into the object.
func (r CreateOrderRequest) MarshalJSON() ([]byte, error) {
	type plain CreateOrderRequest

	return marshalWithExtra(plain(r), r.Extra)
}

// PaymentCollection is the payments of a purchase unit.
type PaymentCollection struct {
	Captures       []Capture       `json:"captures,omitempty"`
	Authorizations []Authorization `json:"authorizations,omitempty"`
	Refunds        []Refund        `json:"refunds,omitempty"`
}

// PurchaseUnit is a purchase unit of an order answer.
type PurchaseUnit struct {
	ReferenceID string               `json:"reference_id,omitempty"`
	Amount      *AmountWithBreakdown `json:"amount,omitempty"`
	CustomID    string               `json:"custom_id,omitempty"`
	InvoiceID   string               `json:"invoice_id,omitempty"`
	Payments    *PaymentCollection   `json:"payments,omitempty"`
}

// Order is an Orders v2 order. Resource.Raw has every field PayPal sent.
type Order struct {
	Resource
	ID            string         `json:"id"`
	Intent        string         `json:"intent,omitempty"`
	Status        string         `json:"status,omitempty"`
	PurchaseUnits []PurchaseUnit `json:"purchase_units,omitempty"`
	Payer         Object         `json:"payer,omitempty"`
	PaymentSource Object         `json:"payment_source,omitempty"`
	Links         []Link         `json:"links,omitempty"`
	CreateTime    string         `json:"create_time,omitempty"`
	UpdateTime    string         `json:"update_time,omitempty"`
}

// ApproveLink returns the URL to send the buyer to (the payer-action link, else approve), or "".
func (o *Order) ApproveLink() string { return findLink(o.Links, "payer-action", "approve") }

// Capture returns the first capture of the first purchase unit, or nil.
func (o *Order) Capture() *Capture {
	if len(o.PurchaseUnits) == 0 || o.PurchaseUnits[0].Payments == nil || len(o.PurchaseUnits[0].Payments.Captures) == 0 {
		return nil
	}

	return &o.PurchaseUnits[0].Payments.Captures[0]
}

// CaptureID returns the id of the first capture, or "".
func (o *Order) CaptureID() string {
	if capture := o.Capture(); capture != nil {
		return capture.ID
	}

	return ""
}

// AuthorizationID returns the id of the first authorization of the first purchase unit, or "".
func (o *Order) AuthorizationID() string {
	if len(o.PurchaseUnits) == 0 || o.PurchaseUnits[0].Payments == nil || len(o.PurchaseUnits[0].Payments.Authorizations) == 0 {
		return ""
	}

	return o.PurchaseUnits[0].Payments.Authorizations[0].ID
}

// IsCompleted reports whether the order status is COMPLETED.
func (o *Order) IsCompleted() bool { return o.Status == "COMPLETED" }

// Capture is a captured payment.
type Capture struct {
	Resource
	ID           string `json:"id"`
	Status       string `json:"status,omitempty"`
	Amount       *Money `json:"amount,omitempty"`
	FinalCapture *bool  `json:"final_capture,omitempty"`
	InvoiceID    string `json:"invoice_id,omitempty"`
	CustomID     string `json:"custom_id,omitempty"`
	Links        []Link `json:"links,omitempty"`
	CreateTime   string `json:"create_time,omitempty"`
	UpdateTime   string `json:"update_time,omitempty"`
}

// Authorization is an authorized payment.
type Authorization struct {
	Resource
	ID             string `json:"id"`
	Status         string `json:"status,omitempty"`
	Amount         *Money `json:"amount,omitempty"`
	ExpirationTime string `json:"expiration_time,omitempty"`
	Links          []Link `json:"links,omitempty"`
}

// Refund is a refunded capture.
type Refund struct {
	Resource
	ID          string `json:"id"`
	Status      string `json:"status,omitempty"`
	Amount      *Money `json:"amount,omitempty"`
	InvoiceID   string `json:"invoice_id,omitempty"`
	NoteToPayer string `json:"note_to_payer,omitempty"`
	Links       []Link `json:"links,omitempty"`
	CreateTime  string `json:"create_time,omitempty"`
}

// Subscription is a Subscriptions v1 subscription.
type Subscription struct {
	Resource
	ID               string `json:"id"`
	PlanID           string `json:"plan_id,omitempty"`
	Status           string `json:"status,omitempty"`
	StatusUpdateTime string `json:"status_update_time,omitempty"`
	StartTime        string `json:"start_time,omitempty"`
	Quantity         string `json:"quantity,omitempty"`
	CustomID         string `json:"custom_id,omitempty"`
	Subscriber       Object `json:"subscriber,omitempty"`
	BillingInfo      Object `json:"billing_info,omitempty"`
	Links            []Link `json:"links,omitempty"`
	CreateTime       string `json:"create_time,omitempty"`
}

// ApproveLink returns the URL to send the subscriber to, or "".
func (s *Subscription) ApproveLink() string { return findLink(s.Links, "approve") }

// IsActive reports whether the status is ACTIVE.
func (s *Subscription) IsActive() bool { return s.Status == "ACTIVE" }
