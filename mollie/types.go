package mollie

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Object is a JSON object.
type Object = map[string]any

// Base is embedded in every resource. Raw holds the complete JSON Mollie returned, including fields
// the struct does not model, and Links the _links object.
type Base struct {
	// Raw is the complete JSON of the resource.
	Raw json.RawMessage `json:"-"`
	// Links is the _links object. Entries Mollie sets to null are missing.
	Links map[string]*Link `json:"_links,omitempty"`
}

func (b *Base) setRaw(raw json.RawMessage) { b.Raw = raw }

// Link returns the href of a _links entry.
func (b Base) Link(name string) string {
	if l := b.Links[name]; l != nil {
		return l.Href
	}

	return ""
}

// Link is a _links entry.
type Link struct {
	Href string `json:"href"`
	Type string `json:"type,omitempty"`
}

// Amount is a money amount: an ISO 4217 currency and a decimal string with the right number of
// decimals ("10.00"; Mollie requires a string, never a float).
type Amount struct {
	Currency string `json:"currency"`
	Value    string `json:"value"`
}

// NewAmount returns an amount from a ready decimal string.
func NewAmount(currency, value string) *Amount {
	return &Amount{Currency: strings.ToUpper(currency), Value: value}
}

// CurrencyDecimals is how many decimals Mollie expects for a currency (JPY and ISK have none).
func CurrencyDecimals(currency string) int {
	switch strings.ToUpper(currency) {
	case "JPY", "ISK":
		return 0
	}

	return 2
}

// AmountFromMinor builds an amount from minor units: AmountFromMinor("EUR", 1000) is 10.00.
func AmountFromMinor(currency string, minor int64) *Amount {
	currency = strings.ToUpper(currency)
	decimals := CurrencyDecimals(currency)
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	if decimals == 0 {
		return &Amount{Currency: currency, Value: sign + strconv.FormatInt(minor, 10)}
	}
	factor := int64(1)
	for range decimals {
		factor *= 10
	}

	return &Amount{Currency: currency, Value: fmt.Sprintf("%s%d.%0*d", sign, minor/factor, decimals, minor%factor)}
}

// MinorUnits returns the value in minor units; ok is false when the value is not a valid decimal.
func (a Amount) MinorUnits() (minor int64, ok bool) {
	decimals := CurrencyDecimals(a.Currency)
	digits, negative := strings.CutPrefix(a.Value, "-")
	whole, fraction, _ := strings.Cut(digits, ".")
	if whole == "" || len(fraction) > decimals {
		return 0, false
	}
	for _, r := range whole + fraction {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	fraction += strings.Repeat("0", decimals-len(fraction))
	n, err := strconv.ParseInt(whole+fraction, 10, 64)
	if err != nil {
		return 0, false
	}
	if negative {
		n = -n
	}

	return n, true
}

// String formats the amount as "10.00 EUR".
func (a Amount) String() string { return a.Value + " " + a.Currency }

func positive(a *Amount) bool {
	if a == nil {
		return false
	}
	n, ok := a.MinorUnits()

	return ok && n > 0
}

// Query is an ordered set of query parameters: pagination (From, Limit, Sort) and endpoint specific
// filters such as profileId, embed or testmode.
type Query struct{ pairs [][2]string }

// NewQuery returns an empty query.
func NewQuery() Query { return Query{} }

// With adds or replaces one parameter.
func (q Query) With(key, value string) Query {
	out := Query{}
	for _, p := range q.pairs {
		if p[0] != key {
			out.pairs = append(out.pairs, p)
		}
	}
	out.pairs = append(out.pairs, [2]string{key, value})

	return out
}

// From starts after this object id (cursor pagination).
func (q Query) From(id string) Query { return q.With("from", id) }

// Limit returns at most n objects (Mollie caps it at 250).
func (q Query) Limit(n int) Query { return q.With("limit", strconv.Itoa(n)) }

// Sort sets the direction: "asc" (oldest first) or "desc" (newest first, the default).
func (q Query) Sort(direction string) Query { return q.With("sort", direction) }

// Testmode requests test data when authenticating with an access token.
func (q Query) Testmode(on bool) Query { return q.With("testmode", strconv.FormatBool(on)) }

// Embed embeds related resources, such as "refunds" or "chargebacks".
func (q Query) Embed(resources ...string) Query { return q.With("embed", strings.Join(resources, ",")) }

// Has reports whether a parameter is set.
func (q Query) Has(key string) bool {
	for _, p := range q.pairs {
		if p[0] == key {
			return true
		}
	}

	return false
}

// Encode returns the query string, percent-encoded, in insertion order.
func (q Query) Encode() string {
	parts := make([]string, 0, len(q.pairs))
	for _, p := range q.pairs {
		parts = append(parts, url.QueryEscape(p[0])+"="+url.QueryEscape(p[1]))
	}

	return strings.NewReplacer("+", "%20").Replace(strings.Join(parts, "&"))
}

// Page is one page of a list endpoint: the items of _embedded.<name>, the count and the _links.
// Follow NextCursor with Query.From to read the next page.
type Page[T any] struct {
	Items []T
	Count int
	Links map[string]*Link
	// Raw is the complete JSON of the page.
	Raw json.RawMessage
}

// UnmarshalJSON reads the first array under _embedded as the items.
func (p *Page[T]) UnmarshalJSON(data []byte) error {
	var raw struct {
		Count    *int                       `json:"count"`
		Embedded map[string]json.RawMessage `json:"_embedded"`
		Links    map[string]*Link           `json:"_links"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p.Items, p.Links, p.Raw = nil, raw.Links, append(json.RawMessage(nil), data...)
	names := make([]string, 0, len(raw.Embedded))
	for name := range raw.Embedded {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var items []T
		if err := json.Unmarshal(raw.Embedded[name], &items); err == nil {
			p.Items = items

			break
		}
	}
	p.Count = len(p.Items)
	if raw.Count != nil {
		p.Count = *raw.Count
	}

	return nil
}

func (p *Page[T]) cursor(name string) string {
	l := p.Links[name]
	if l == nil {
		return ""
	}
	_, query, ok := strings.Cut(l.Href, "?")
	if !ok {
		return ""
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return ""
	}

	return values.Get("from")
}

// NextCursor is the from cursor of the next page, empty when there is none.
func (p *Page[T]) NextCursor() string { return p.cursor("next") }

// PreviousCursor is the from cursor of the previous page, empty when there is none.
func (p *Page[T]) PreviousCursor() string { return p.cursor("previous") }

// HasNext reports whether a next page exists.
func (p *Page[T]) HasNext() bool { return p.NextCursor() != "" }

// Payment is a payment (tr_...). https://docs.mollie.com/reference/get-payment
type Payment struct {
	Base
	Resource          string         `json:"resource,omitempty"`
	ID                string         `json:"id,omitempty"`
	Mode              string         `json:"mode,omitempty"`
	Status            string         `json:"status,omitempty"`
	Amount            *Amount        `json:"amount,omitempty"`
	AmountRefunded    *Amount        `json:"amountRefunded,omitempty"`
	AmountRemaining   *Amount        `json:"amountRemaining,omitempty"`
	AmountCaptured    *Amount        `json:"amountCaptured,omitempty"`
	AmountChargedBack *Amount        `json:"amountChargedBack,omitempty"`
	SettlementAmount  *Amount        `json:"settlementAmount,omitempty"`
	Description       string         `json:"description,omitempty"`
	Method            string         `json:"method,omitempty"`
	Metadata          any            `json:"metadata,omitempty"`
	ProfileID         string         `json:"profileId,omitempty"`
	CustomerID        string         `json:"customerId,omitempty"`
	SequenceType      string         `json:"sequenceType,omitempty"`
	MandateID         string         `json:"mandateId,omitempty"`
	SubscriptionID    string         `json:"subscriptionId,omitempty"`
	OrderID           string         `json:"orderId,omitempty"`
	SettlementID      string         `json:"settlementId,omitempty"`
	RedirectURL       string         `json:"redirectUrl,omitempty"`
	CancelURL         string         `json:"cancelUrl,omitempty"`
	WebhookURL        string         `json:"webhookUrl,omitempty"`
	Locale            string         `json:"locale,omitempty"`
	CountryCode       string         `json:"countryCode,omitempty"`
	CaptureMode       string         `json:"captureMode,omitempty"`
	Details           map[string]any `json:"details,omitempty"`
	ApplicationFee    map[string]any `json:"applicationFee,omitempty"`
	StatusReason      map[string]any `json:"statusReason,omitempty"`
	IsCancelable      *bool          `json:"isCancelable,omitempty"`
	CreatedAt         string         `json:"createdAt,omitempty"`
	PaidAt            string         `json:"paidAt,omitempty"`
	AuthorizedAt      string         `json:"authorizedAt,omitempty"`
	CanceledAt        string         `json:"canceledAt,omitempty"`
	ExpiresAt         string         `json:"expiresAt,omitempty"`
	ExpiredAt         string         `json:"expiredAt,omitempty"`
	FailedAt          string         `json:"failedAt,omitempty"`
}

// IsPaid reports status == "paid".
func (p *Payment) IsPaid() bool { return p.Status == "paid" }

// IsOpen reports status == "open".
func (p *Payment) IsOpen() bool { return p.Status == "open" }

// IsPending reports status == "pending".
func (p *Payment) IsPending() bool { return p.Status == "pending" }

// IsAuthorized reports status == "authorized".
func (p *Payment) IsAuthorized() bool { return p.Status == "authorized" }

// IsCanceled reports status == "canceled".
func (p *Payment) IsCanceled() bool { return p.Status == "canceled" }

// IsExpired reports status == "expired".
func (p *Payment) IsExpired() bool { return p.Status == "expired" }

// IsFailed reports status == "failed".
func (p *Payment) IsFailed() bool { return p.Status == "failed" }

// IsRecurring reports sequenceType == "recurring".
func (p *Payment) IsRecurring() bool { return p.SequenceType == "recurring" }

// HasRefunds reports whether part or all of the payment was refunded.
func (p *Payment) HasRefunds() bool { return positive(p.AmountRefunded) }

// HasChargebacks reports whether the payment was charged back.
func (p *Payment) HasChargebacks() bool { return positive(p.AmountChargedBack) }

// CheckoutURL is where to send the customer to pay (_links.checkout).
func (p *Payment) CheckoutURL() string { return p.Link("checkout") }

// Refund is a refund (re_...). https://docs.mollie.com/reference/get-refund
type Refund struct {
	Base
	Resource         string  `json:"resource,omitempty"`
	ID               string  `json:"id,omitempty"`
	Mode             string  `json:"mode,omitempty"`
	Amount           *Amount `json:"amount,omitempty"`
	SettlementAmount *Amount `json:"settlementAmount,omitempty"`
	Description      string  `json:"description,omitempty"`
	Status           string  `json:"status,omitempty"`
	PaymentID        string  `json:"paymentId,omitempty"`
	SettlementID     string  `json:"settlementId,omitempty"`
	Metadata         any     `json:"metadata,omitempty"`
	CreatedAt        string  `json:"createdAt,omitempty"`
}

// Capture is a capture (cpt_...). https://docs.mollie.com/reference/get-capture
type Capture struct {
	Base
	Resource         string  `json:"resource,omitempty"`
	ID               string  `json:"id,omitempty"`
	Mode             string  `json:"mode,omitempty"`
	Amount           *Amount `json:"amount,omitempty"`
	SettlementAmount *Amount `json:"settlementAmount,omitempty"`
	Status           string  `json:"status,omitempty"`
	PaymentID        string  `json:"paymentId,omitempty"`
	ShipmentID       string  `json:"shipmentId,omitempty"`
	SettlementID     string  `json:"settlementId,omitempty"`
	Metadata         any     `json:"metadata,omitempty"`
	CreatedAt        string  `json:"createdAt,omitempty"`
}

// Chargeback is a chargeback (chb_...). https://docs.mollie.com/reference/get-chargeback
type Chargeback struct {
	Base
	Resource         string         `json:"resource,omitempty"`
	ID               string         `json:"id,omitempty"`
	Amount           *Amount        `json:"amount,omitempty"`
	SettlementAmount *Amount        `json:"settlementAmount,omitempty"`
	CreatedAt        string         `json:"createdAt,omitempty"`
	ReversedAt       string         `json:"reversedAt,omitempty"`
	PaymentID        string         `json:"paymentId,omitempty"`
	Reason           map[string]any `json:"reason,omitempty"`
}

// Customer is a customer (cst_...). https://docs.mollie.com/reference/get-customer
type Customer struct {
	Base
	Resource  string `json:"resource,omitempty"`
	ID        string `json:"id,omitempty"`
	Mode      string `json:"mode,omitempty"`
	Name      string `json:"name,omitempty"`
	Email     string `json:"email,omitempty"`
	Locale    string `json:"locale,omitempty"`
	Metadata  any    `json:"metadata,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// Mandate is a mandate (mdt_...). https://docs.mollie.com/reference/get-mandate
type Mandate struct {
	Base
	Resource         string         `json:"resource,omitempty"`
	ID               string         `json:"id,omitempty"`
	Mode             string         `json:"mode,omitempty"`
	Status           string         `json:"status,omitempty"`
	Method           string         `json:"method,omitempty"`
	Details          map[string]any `json:"details,omitempty"`
	CustomerID       string         `json:"customerId,omitempty"`
	MandateReference string         `json:"mandateReference,omitempty"`
	SignatureDate    string         `json:"signatureDate,omitempty"`
	CreatedAt        string         `json:"createdAt,omitempty"`
}

// Subscription is a subscription (sub_...). https://docs.mollie.com/reference/get-subscription
type Subscription struct {
	Base
	Resource        string         `json:"resource,omitempty"`
	ID              string         `json:"id,omitempty"`
	Mode            string         `json:"mode,omitempty"`
	Status          string         `json:"status,omitempty"`
	Amount          *Amount        `json:"amount,omitempty"`
	Times           *int           `json:"times,omitempty"`
	TimesRemaining  *int           `json:"timesRemaining,omitempty"`
	Interval        string         `json:"interval,omitempty"`
	StartDate       string         `json:"startDate,omitempty"`
	NextPaymentDate string         `json:"nextPaymentDate,omitempty"`
	Description     string         `json:"description,omitempty"`
	Method          string         `json:"method,omitempty"`
	MandateID       string         `json:"mandateId,omitempty"`
	CustomerID      string         `json:"customerId,omitempty"`
	WebhookURL      string         `json:"webhookUrl,omitempty"`
	Metadata        any            `json:"metadata,omitempty"`
	ApplicationFee  map[string]any `json:"applicationFee,omitempty"`
	CanceledAt      string         `json:"canceledAt,omitempty"`
	CreatedAt       string         `json:"createdAt,omitempty"`
}

// Order is an order (ord_...) of the deprecated Orders API. https://docs.mollie.com/reference/orders-api
type Order struct {
	Base
	Resource        string           `json:"resource,omitempty"`
	ID              string           `json:"id,omitempty"`
	Mode            string           `json:"mode,omitempty"`
	Status          string           `json:"status,omitempty"`
	Amount          *Amount          `json:"amount,omitempty"`
	OrderNumber     string           `json:"orderNumber,omitempty"`
	Locale          string           `json:"locale,omitempty"`
	Method          string           `json:"method,omitempty"`
	RedirectURL     string           `json:"redirectUrl,omitempty"`
	WebhookURL      string           `json:"webhookUrl,omitempty"`
	BillingAddress  map[string]any   `json:"billingAddress,omitempty"`
	ShippingAddress map[string]any   `json:"shippingAddress,omitempty"`
	Lines           []map[string]any `json:"lines,omitempty"`
	Metadata        any              `json:"metadata,omitempty"`
	CreatedAt       string           `json:"createdAt,omitempty"`
	ExpiresAt       string           `json:"expiresAt,omitempty"`
}

// Shipment is a shipment (shp_...) of an order. https://docs.mollie.com/reference/shipments-api
type Shipment struct {
	Base
	Resource  string           `json:"resource,omitempty"`
	ID        string           `json:"id,omitempty"`
	OrderID   string           `json:"orderId,omitempty"`
	Tracking  map[string]any   `json:"tracking,omitempty"`
	Lines     []map[string]any `json:"lines,omitempty"`
	CreatedAt string           `json:"createdAt,omitempty"`
}

// Method is a payment method. https://docs.mollie.com/reference/get-method
type Method struct {
	Base
	Resource      string         `json:"resource,omitempty"`
	ID            string         `json:"id,omitempty"`
	Description   string         `json:"description,omitempty"`
	MinimumAmount *Amount        `json:"minimumAmount,omitempty"`
	MaximumAmount *Amount        `json:"maximumAmount,omitempty"`
	Image         map[string]any `json:"image,omitempty"`
	Status        string         `json:"status,omitempty"`
	Issuers       any            `json:"issuers,omitempty"`
	Pricing       any            `json:"pricing,omitempty"`
}

// Settlement is a settlement (stl_...). https://docs.mollie.com/reference/get-settlement
type Settlement struct {
	Base
	Resource  string         `json:"resource,omitempty"`
	ID        string         `json:"id,omitempty"`
	Reference string         `json:"reference,omitempty"`
	CreatedAt string         `json:"createdAt,omitempty"`
	SettledAt string         `json:"settledAt,omitempty"`
	Status    string         `json:"status,omitempty"`
	Amount    *Amount        `json:"amount,omitempty"`
	BalanceID string         `json:"balanceId,omitempty"`
	InvoiceID string         `json:"invoiceId,omitempty"`
	Periods   map[string]any `json:"periods,omitempty"`
}

// Profile is a website profile (pfl_...). https://docs.mollie.com/reference/get-profile
type Profile struct {
	Base
	Resource         string         `json:"resource,omitempty"`
	ID               string         `json:"id,omitempty"`
	Mode             string         `json:"mode,omitempty"`
	Name             string         `json:"name,omitempty"`
	Website          string         `json:"website,omitempty"`
	Email            string         `json:"email,omitempty"`
	Phone            string         `json:"phone,omitempty"`
	Description      string         `json:"description,omitempty"`
	BusinessCategory string         `json:"businessCategory,omitempty"`
	Status           string         `json:"status,omitempty"`
	Review           map[string]any `json:"review,omitempty"`
	CreatedAt        string         `json:"createdAt,omitempty"`
}

// Organization is an organization (org_...). https://docs.mollie.com/reference/get-organization
type Organization struct {
	Base
	Resource           string         `json:"resource,omitempty"`
	ID                 string         `json:"id,omitempty"`
	Name               string         `json:"name,omitempty"`
	Locale             string         `json:"locale,omitempty"`
	Address            map[string]any `json:"address,omitempty"`
	RegistrationNumber string         `json:"registrationNumber,omitempty"`
	VATNumber          string         `json:"vatNumber,omitempty"`
	Email              string         `json:"email,omitempty"`
}

// Permission is a permission of an access token. https://docs.mollie.com/reference/permissions-api
type Permission struct {
	Base
	Resource    string `json:"resource,omitempty"`
	ID          string `json:"id,omitempty"`
	Description string `json:"description,omitempty"`
	Granted     bool   `json:"granted"`
}

// Balance is a balance (bal_...). https://docs.mollie.com/reference/get-balance
type Balance struct {
	Base
	Resource            string         `json:"resource,omitempty"`
	ID                  string         `json:"id,omitempty"`
	Mode                string         `json:"mode,omitempty"`
	Currency            string         `json:"currency,omitempty"`
	Description         string         `json:"description,omitempty"`
	Status              string         `json:"status,omitempty"`
	TransferFrequency   string         `json:"transferFrequency,omitempty"`
	TransferThreshold   *Amount        `json:"transferThreshold,omitempty"`
	TransferReference   string         `json:"transferReference,omitempty"`
	TransferDestination map[string]any `json:"transferDestination,omitempty"`
	AvailableAmount     *Amount        `json:"availableAmount,omitempty"`
	IncomingAmount      *Amount        `json:"incomingAmount,omitempty"`
	OutgoingAmount      *Amount        `json:"outgoingAmount,omitempty"`
	CreatedAt           string         `json:"createdAt,omitempty"`
}

// PaymentLink is a payment link (pl_...). https://docs.mollie.com/reference/get-payment-link
type PaymentLink struct {
	Base
	Resource    string  `json:"resource,omitempty"`
	ID          string  `json:"id,omitempty"`
	Mode        string  `json:"mode,omitempty"`
	Description string  `json:"description,omitempty"`
	Amount      *Amount `json:"amount,omitempty"`
	Archived    *bool   `json:"archived,omitempty"`
	RedirectURL string  `json:"redirectUrl,omitempty"`
	WebhookURL  string  `json:"webhookUrl,omitempty"`
	ProfileID   string  `json:"profileId,omitempty"`
	CreatedAt   string  `json:"createdAt,omitempty"`
	PaidAt      string  `json:"paidAt,omitempty"`
	ExpiresAt   string  `json:"expiresAt,omitempty"`
}

// PaymentURL is the URL to give to the customer (_links.paymentLink).
func (l *PaymentLink) PaymentURL() string { return l.Link("paymentLink") }

// IsPaid reports whether the link has been paid.
func (l *PaymentLink) IsPaid() bool { return l.PaidAt != "" }

// Terminal is a point of sale terminal (term_...). https://docs.mollie.com/reference/terminals-api
type Terminal struct {
	Base
	Resource     string `json:"resource,omitempty"`
	ID           string `json:"id,omitempty"`
	Mode         string `json:"mode,omitempty"`
	Status       string `json:"status,omitempty"`
	Brand        string `json:"brand,omitempty"`
	Model        string `json:"model,omitempty"`
	SerialNumber string `json:"serialNumber,omitempty"`
	Currency     string `json:"currency,omitempty"`
	Description  string `json:"description,omitempty"`
	ProfileID    string `json:"profileId,omitempty"`
	CreatedAt    string `json:"createdAt,omitempty"`
}

// WebhookSubscription is a webhook subscription (hook_...) of the Webhooks API.
// https://docs.mollie.com/reference/create-webhook
//
// WebhookSecret is the signing secret, only returned when the webhook is created. String and
// GoString never print it.
type WebhookSubscription struct {
	Base
	Resource      string `json:"resource,omitempty"`
	ID            string `json:"id,omitempty"`
	Mode          string `json:"mode,omitempty"`
	Name          string `json:"name,omitempty"`
	URL           string `json:"url,omitempty"`
	ProfileID     string `json:"profileId,omitempty"`
	EventTypes    any    `json:"eventTypes,omitempty"`
	Status        string `json:"status,omitempty"`
	WebhookSecret string `json:"webhookSecret,omitempty"`
	CreatedAt     string `json:"createdAt,omitempty"`
}

// String hides the signing secret.
func (w WebhookSubscription) String() string {
	return fmt.Sprintf("WebhookSubscription{ID:%s, Name:%s, URL:%s, Status:%s, WebhookSecret:%s}", w.ID, w.Name, w.URL, w.Status, redact(w.WebhookSecret))
}

// GoString hides the signing secret for %#v and %+v on pointers.
func (w WebhookSubscription) GoString() string { return w.String() }
