package paypal

import (
	"maps"
	"slices"
)

var baseExperienceFields = []string{"brand_name", "locale", "shipping_preference", "return_url", "cancel_url"}

// experienceFields returns the experience context fields each payment method accepts, or nil for an unknown method.
func experienceFields(method string) ([]string, bool) {
	switch method {
	case "paypal":
		return []string{
			"brand_name", "locale", "shipping_preference", "contact_preference", "return_url", "cancel_url",
			"app_switch_context", "landing_page", "user_action", "payment_method_preference", "order_update_callback_config",
		}, true
	case "venmo":
		return []string{"brand_name", "shipping_preference", "order_update_callback_config", "user_action"}, true
	case "card", "apple_pay", "google_pay":
		return []string{"return_url", "cancel_url"}, true
	case "token":
		return []string{}, true
	case "crypto":
		return []string{"locale", "return_url", "cancel_url"}, true
	case "blik":
		return append(slices.Clone(baseExperienceFields), "consumer_ip", "consumer_user_agent"), true
	case "bancontact", "eps", "giropay", "ideal", "mybank", "p24", "sofort", "trustly":
		return baseExperienceFields, true
	}

	return nil, false
}

var subscriptionExperienceFields = []string{
	"brand_name", "locale", "shipping_preference", "user_action", "payment_method", "return_url", "cancel_url",
}

// ExperienceContext is the buyer experience (brand name, return URLs, shipping preference ...) shared by
// the payment methods. When it is attached to a PaymentSource it is filtered to the fields each payment
// method accepts, as in the PHP helpers. Methods chain; the first invalid input is reported by Err and Build.
type ExperienceContext struct {
	fields Object
	err    error
}

// NewExperienceContext returns an empty context.
func NewExperienceContext() *ExperienceContext { return &ExperienceContext{fields: Object{}} }

// Set sets any field.
func (e *ExperienceContext) Set(key string, value any) *ExperienceContext {
	e.fields[key] = value

	return e
}

// BrandName sets the brand name.
func (e *ExperienceContext) BrandName(brand string) *ExperienceContext {
	return e.Set("brand_name", brand)
}

// ReturnAndCancelURL sets return_url and cancel_url.
func (e *ExperienceContext) ReturnAndCancelURL(returnURL, cancelURL string) *ExperienceContext {
	return e.Set("return_url", returnURL).Set("cancel_url", cancelURL)
}

// Locale sets the locale, such as "en-US".
func (e *ExperienceContext) Locale(locale string) *ExperienceContext { return e.Set("locale", locale) }

// ShippingPreference sets GET_FROM_FILE, NO_SHIPPING or SET_PROVIDED_ADDRESS.
func (e *ExperienceContext) ShippingPreference(preference string) *ExperienceContext {
	return e.Set("shipping_preference", preference)
}

// UserAction sets CONTINUE or PAY_NOW.
func (e *ExperienceContext) UserAction(action string) *ExperienceContext {
	return e.Set("user_action", action)
}

// LandingPage sets LOGIN, GUEST_CHECKOUT or NO_PREFERENCE.
func (e *ExperienceContext) LandingPage(page string) *ExperienceContext {
	return e.Set("landing_page", page)
}

// PaymentMethodPreference sets UNRESTRICTED or IMMEDIATE_PAYMENT_REQUIRED.
func (e *ExperienceContext) PaymentMethodPreference(preference string) *ExperienceContext {
	return e.Set("payment_method_preference", preference)
}

// ShippingAddressChangeCallback sets order_update_callback_config. The events must be one or more of
// SHIPPING_ADDRESS and SHIPPING_OPTIONS.
func (e *ExperienceContext) ShippingAddressChangeCallback(url string, events ...string) *ExperienceContext {
	if len(events) == 0 || slices.ContainsFunc(events, func(ev string) bool { return ev != "SHIPPING_ADDRESS" && ev != "SHIPPING_OPTIONS" }) {
		if e.err == nil {
			e.err = invalidf("Callback events must be one or more of: SHIPPING_ADDRESS, SHIPPING_OPTIONS.")
		}

		return e
	}
	unique := []string{}
	for _, ev := range events {
		if !slices.Contains(unique, ev) {
			unique = append(unique, ev)
		}
	}

	return e.Set("order_update_callback_config", Object{"callback_url": url, "callback_events": unique})
}

// Err returns the first invalid input, or nil.
func (e *ExperienceContext) Err() error { return e.err }

// IsEmpty reports whether no field is set.
func (e *ExperienceContext) IsEmpty() bool { return len(e.fields) == 0 }

// Fields returns a copy of every field that was set.
func (e *ExperienceContext) Fields() Object { return maps.Clone(e.fields) }

// ForMethod returns the fields the payment method accepts. An unknown method keeps every field.
func (e *ExperienceContext) ForMethod(method string) Object {
	allowed, known := experienceFields(method)
	if !known {
		return maps.Clone(e.fields)
	}

	return filterFields(e.fields, allowed)
}

// ForSubscription returns the fields a subscription's application_context accepts.
func (e *ExperienceContext) ForSubscription() Object {
	return filterFields(e.fields, subscriptionExperienceFields)
}

func filterFields(fields Object, allowed []string) Object {
	out := Object{}
	for key, value := range fields {
		if slices.Contains(allowed, key) {
			out[key] = value
		}
	}

	return out
}

// StoredCredential is the stored_credential object of card, Apple Pay and PayPal payment sources.
type StoredCredential struct {
	fields Object
}

// NewStoredCredential returns a stored credential with payment_initiator (CUSTOMER or MERCHANT),
// payment_type (ONE_TIME, RECURRING or UNSCHEDULED) and usage_pattern.
func NewStoredCredential(initiator, paymentType, usagePattern string) *StoredCredential {
	return &StoredCredential{fields: Object{
		"payment_initiator": initiator,
		"payment_type":      paymentType,
		"usage_pattern":     usagePattern,
	}}
}

// Usage sets FIRST, SUBSEQUENT or DERIVED.
func (s *StoredCredential) Usage(usage string) *StoredCredential {
	s.fields["usage"] = usage

	return s
}

// PreviousTransaction sets previous_network_transaction_reference. An empty id leaves it unset; empty
// date, acquirer reference number and network are omitted.
func (s *StoredCredential) PreviousTransaction(id, date, acquirerReferenceNumber, network string) *StoredCredential {
	if id == "" {
		return s
	}
	reference := Object{"id": id}
	for key, value := range map[string]string{"date": date, "acquirer_reference_number": acquirerReferenceNumber, "network": network} {
		if value != "" {
			reference[key] = value
		}
	}
	s.fields["previous_network_transaction_reference"] = reference

	return s
}

// ForMethod returns the fields the payment method accepts, or nil when it has no stored credential.
func (s *StoredCredential) ForMethod(method string) Object {
	var allowed []string
	switch method {
	case "card", "apple_pay":
		allowed = []string{"payment_initiator", "payment_type", "usage", "previous_network_transaction_reference"}
	case "paypal":
		allowed = []string{"payment_initiator", "usage_pattern", "usage"}
	default:
		return nil
	}

	return filterFields(s.fields, allowed)
}

type sourceEntry struct {
	name    string
	details Object
}

// PaymentSource builds the payment_source object of orders and the payload of the vault token calls.
// Methods chain; the first invalid input is reported by Build.
type PaymentSource struct {
	sources    []sourceEntry
	customerID string
	experience *ExperienceContext
	stored     *StoredCredential
	err        error
}

// NewPaymentSource returns an empty payment source.
func NewPaymentSource() *PaymentSource { return &PaymentSource{} }

// Method sets the details of a payment method (paypal, card, venmo, token ...), replacing earlier details of it.
func (p *PaymentSource) Method(method string, details Object) *PaymentSource {
	if details == nil {
		details = Object{}
	}
	for i := range p.sources {
		if p.sources[i].name == method {
			p.sources[i].details = details

			return p
		}
	}
	p.sources = append(p.sources, sourceEntry{method, details})

	return p
}

// Token sets a vault token source: its id and type (PAYMENT_METHOD_TOKEN or SETUP_TOKEN).
func (p *PaymentSource) Token(id, tokenType string) *PaymentSource {
	return p.Method("token", Object{"id": id, "type": tokenType})
}

// Card sets the card source.
func (p *PaymentSource) Card(details Object) *PaymentSource { return p.Method("card", details) }

// PayPal sets the PayPal wallet source.
func (p *PaymentSource) PayPal(details Object) *PaymentSource { return p.Method("paypal", details) }

// Venmo sets the Venmo source.
func (p *PaymentSource) Venmo(details Object) *PaymentSource { return p.Method("venmo", details) }

// ApplePay sets the Apple Pay source.
func (p *PaymentSource) ApplePay(details Object) *PaymentSource {
	return p.Method("apple_pay", details)
}

// GooglePay sets the Google Pay source.
func (p *PaymentSource) GooglePay(details Object) *PaymentSource {
	return p.Method("google_pay", details)
}

// PayUponInvoice sets the Pay upon Invoice source.
func (p *PaymentSource) PayUponInvoice(details Object) *PaymentSource {
	return p.Method("pay_upon_invoice", details)
}

func (p *PaymentSource) cardEntry() Object {
	for i := range p.sources {
		if p.sources[i].name == "card" {
			return p.sources[i].details
		}
	}
	p.sources = append(p.sources, sourceEntry{"card", Object{}})

	return p.sources[len(p.sources)-1].details
}

// CardBillingAddress sets the card's billing_address. Empty fields are omitted.
func (p *PaymentSource) CardBillingAddress(addressLine1, adminArea2, adminArea1, postalCode, countryCode, addressLine2 string) *PaymentSource {
	address := Object{}
	for key, value := range map[string]string{
		"address_line_1": addressLine1, "address_line_2": addressLine2, "admin_area_2": adminArea2,
		"admin_area_1": adminArea1, "postal_code": postalCode, "country_code": countryCode,
	} {
		if value != "" {
			address[key] = value
		}
	}
	p.cardEntry()["billing_address"] = address

	return p
}

func (p *PaymentSource) cardAttribute(key string, value any) *PaymentSource {
	card := p.cardEntry()
	attributes, ok := card["attributes"].(Object)
	if !ok {
		attributes = Object{}
		card["attributes"] = attributes
	}
	attributes[key] = value

	return p
}

// CardVaulting sets the card's attributes.vault.store_in_vault (ON_SUCCESS).
func (p *PaymentSource) CardVaulting(storeInVault string) *PaymentSource {
	return p.cardAttribute("vault", Object{"store_in_vault": storeInVault})
}

// CardVerification sets the card's attributes.verification.method (SCA_ALWAYS, SCA_WHEN_REQUIRED, 3D_SECURE, AVS_CVV).
func (p *PaymentSource) CardVerification(method string) *PaymentSource {
	return p.cardAttribute("verification", Object{"method": method})
}

// CustomerID sets the customer id sent with the vault token calls.
func (p *PaymentSource) CustomerID(id string) *PaymentSource {
	p.customerID = id

	return p
}

// ExperienceContext attaches the buyer experience, filtered to the first payment method's fields.
func (p *PaymentSource) ExperienceContext(context *ExperienceContext) *PaymentSource {
	p.experience = context
	if context != nil && context.err != nil && p.err == nil {
		p.err = context.err
	}

	return p
}

// StoredCredential attaches a stored credential, filtered to the first payment method's fields.
func (p *PaymentSource) StoredCredential(credential *StoredCredential) *PaymentSource {
	p.stored = credential

	return p
}

// GetCustomerID returns the customer id.
func (p *PaymentSource) GetCustomerID() string { return p.customerID }

// Raw returns the payment methods exactly as set, without experience context or stored credential.
func (p *PaymentSource) Raw() Object {
	out := Object{}
	for _, entry := range p.sources {
		out[entry.name] = entry.details
	}

	return out
}

// IsEmpty reports whether nothing is set.
func (p *PaymentSource) IsEmpty() bool {
	return len(p.sources) == 0 && (p.experience == nil || p.experience.IsEmpty()) && p.stored == nil
}

// Build returns the payment_source object. The experience context and stored credential go into the
// first payment method (a paypal source when none is set), filtered to the fields it accepts.
func (p *PaymentSource) Build() (Object, error) {
	if p.err != nil {
		return nil, p.err
	}
	sources := make([]sourceEntry, len(p.sources))
	for i, entry := range p.sources {
		sources[i] = sourceEntry{entry.name, maps.Clone(entry.details)}
	}
	hasContext := p.experience != nil && !p.experience.IsEmpty()
	if hasContext || p.stored != nil {
		if len(sources) == 0 {
			sources = append(sources, sourceEntry{"paypal", Object{}})
		}
		first := sources[0]
		if hasContext {
			if context := p.experience.ForMethod(first.name); len(context) > 0 {
				first.details["experience_context"] = context
			}
		}
		if p.stored != nil {
			if stored := p.stored.ForMethod(first.name); stored != nil {
				first.details["stored_credential"] = stored
			}
		}
	}
	out := Object{}
	for _, entry := range sources {
		out[entry.name] = entry.details
	}

	return out, nil
}

// tokenPayload returns the body of the vault token calls: payment_source and customer.
func (p *PaymentSource) tokenPayload() Object {
	payload := Object{}
	if source := p.Raw(); len(source) > 0 {
		payload["payment_source"] = source
	}
	if p.customerID != "" {
		payload["customer"] = Object{"id": p.customerID}
	}

	return payload
}
