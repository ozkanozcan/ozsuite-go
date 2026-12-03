package paypal

import (
	"context"
	"math/big"
	"slices"
	"strings"
	"time"
)

type productSpec struct {
	existing                          string
	name, description, kind, category string
}

type planSpec struct {
	existing    string
	name        string
	description string
	cycle       planCycle
}

// SubscriptionBuilder sets up a product, a billing plan and a subscription in one go (Subscriptions\Helpers).
// Methods chain; the first invalid input is reported by SetupSubscription. Prices are decimal strings.
type SubscriptionBuilder struct {
	product          *productSpec
	plan             *planSpec
	trial            *planCycle
	failureThreshold int
	setupFee         *big.Rat
	shippingAddress  Object
	taxes            Object
	customID         string
	experience       *ExperienceContext
	err              error
}

// NewSubscriptionBuilder returns an empty builder.
func NewSubscriptionBuilder() *SubscriptionBuilder { return &SubscriptionBuilder{} }

func (b *SubscriptionBuilder) fail(err error) *SubscriptionBuilder {
	if b.err == nil {
		b.err = err
	}

	return b
}

// AddProduct sets a new product to create (the first call wins, like the PHP helper). kind is PHYSICAL,
// DIGITAL or SERVICE; category is a PayPal product category such as SOFTWARE.
func (b *SubscriptionBuilder) AddProduct(name, description, kind, category string) *SubscriptionBuilder {
	if b.product == nil {
		b.product = &productSpec{name: name, description: description, kind: kind, category: category}
	}

	return b
}

// AddProductByID uses an existing catalog product.
func (b *SubscriptionBuilder) AddProductByID(productID string) *SubscriptionBuilder {
	b.product = &productSpec{existing: productID}

	return b
}

// AddBillingPlanByID uses an existing billing plan.
func (b *SubscriptionBuilder) AddBillingPlanByID(planID string) *SubscriptionBuilder {
	b.plan = &planSpec{existing: planID}

	return b
}

// AddPlanTrialPricing adds a trial cycle to the new plan. interval is DAY, WEEK, MONTH or YEAR.
func (b *SubscriptionBuilder) AddPlanTrialPricing(interval string, count int, price string, totalCycles int) *SubscriptionBuilder {
	unit, err := validateInterval(interval)
	if err != nil {
		return b.fail(err)
	}
	rat, err := parseDecimal(price)
	if err != nil {
		return b.fail(err)
	}
	b.trial = &planCycle{trial: true, intervalUnit: unit, intervalCount: count, price: rat, totalCycles: totalCycles}

	return b
}

func (b *SubscriptionBuilder) newPlan(name, description, price, unit string, count, totalCycles int) *SubscriptionBuilder {
	if b.plan != nil {
		return b
	}
	interval, err := validateInterval(unit)
	if err != nil {
		return b.fail(invalidf("Billing intervals should either be DAY, WEEK, MONTH, YEAR"))
	}
	rat, err := parseDecimal(price)
	if err != nil {
		return b.fail(err)
	}
	b.plan = &planSpec{name: name, description: description, cycle: planCycle{intervalUnit: interval, intervalCount: count, price: rat, totalCycles: totalCycles}}

	return b
}

// AddDailyPlan sets a new daily plan (ignored when a plan is already set).
func (b *SubscriptionBuilder) AddDailyPlan(name, description, price string, totalCycles int) *SubscriptionBuilder {
	return b.newPlan(name, description, price, "DAY", 1, totalCycles)
}

// AddWeeklyPlan sets a new weekly plan.
func (b *SubscriptionBuilder) AddWeeklyPlan(name, description, price string, totalCycles int) *SubscriptionBuilder {
	return b.newPlan(name, description, price, "WEEK", 1, totalCycles)
}

// AddMonthlyPlan sets a new monthly plan.
func (b *SubscriptionBuilder) AddMonthlyPlan(name, description, price string, totalCycles int) *SubscriptionBuilder {
	return b.newPlan(name, description, price, "MONTH", 1, totalCycles)
}

// AddAnnualPlan sets a new yearly plan.
func (b *SubscriptionBuilder) AddAnnualPlan(name, description, price string, totalCycles int) *SubscriptionBuilder {
	return b.newPlan(name, description, price, "YEAR", 1, totalCycles)
}

// AddCustomPlan sets a new plan with any interval.
func (b *SubscriptionBuilder) AddCustomPlan(name, description, price, intervalUnit string, intervalCount, totalCycles int) *SubscriptionBuilder {
	return b.newPlan(name, description, price, intervalUnit, intervalCount, totalCycles)
}

// AddPaymentFailureThreshold sets payment_failure_threshold (default 3).
func (b *SubscriptionBuilder) AddPaymentFailureThreshold(threshold int) *SubscriptionBuilder {
	b.failureThreshold = threshold

	return b
}

// AddSetupFee sets a setup fee for the subscription.
func (b *SubscriptionBuilder) AddSetupFee(price string) *SubscriptionBuilder {
	rat, err := parseDecimal(price)
	if err != nil {
		return b.fail(err)
	}
	b.setupFee = rat

	return b
}

// AddShippingAddress sets the subscriber's shipping address.
func (b *SubscriptionBuilder) AddShippingAddress(fullName, addressLine1, addressLine2, adminArea2, adminArea1, postalCode, countryCode string) *SubscriptionBuilder {
	b.shippingAddress = Object{
		"name": Object{"full_name": fullName},
		"address": Object{
			"address_line_1": addressLine1, "address_line_2": addressLine2, "admin_area_2": adminArea2,
			"admin_area_1": adminArea1, "postal_code": postalCode, "country_code": countryCode,
		},
	}

	return b
}

// AddTaxes sets a tax percentage (a decimal string) and whether prices include it.
func (b *SubscriptionBuilder) AddTaxes(percent string, inclusive bool) *SubscriptionBuilder {
	rat, err := parseDecimal(percent)
	if err != nil {
		return b.fail(err)
	}
	b.taxes = Object{"percentage": percentage(rat), "inclusive": inclusive}

	return b
}

// AddCustomID sets the subscription's custom_id.
func (b *SubscriptionBuilder) AddCustomID(customID string) *SubscriptionBuilder {
	b.customID = customID

	return b
}

// ExperienceContext sets the application_context fields (brand name, return URLs ...).
func (b *SubscriptionBuilder) ExperienceContext(context *ExperienceContext) *SubscriptionBuilder {
	b.experience = context

	return b
}

func (b *SubscriptionBuilder) threshold() int {
	if b.failureThreshold == 0 {
		return 3
	}

	return b.failureThreshold
}

// PlanBody returns the body of the billing plan the builder creates for a product.
func (b *SubscriptionBuilder) PlanBody(productID, currency string) (Object, error) {
	if b.err != nil {
		return nil, b.err
	}
	if b.plan == nil || b.plan.existing != "" {
		return nil, invalidf("No new billing plan configured.")
	}
	cycles := []Object{}
	sequence := 1
	if b.trial != nil {
		cycles = append(cycles, b.trial.json(sequence, currency))
		sequence++
	}
	cycles = append(cycles, b.plan.cycle.json(sequence, currency))
	plan := Object{
		"product_id":     productID,
		"name":           b.plan.name,
		"status":         "ACTIVE",
		"billing_cycles": cycles,
		"payment_preferences": Object{
			"auto_bill_outstanding":     true,
			"setup_fee_failure_action":  "CONTINUE",
			"payment_failure_threshold": b.threshold(),
		},
	}
	setIfNotEmpty(plan, "description", b.plan.description)

	return plan, nil
}

// SubscriptionBody returns the body of the subscription for a plan. A zero start is omitted.
func (b *SubscriptionBuilder) SubscriptionBody(planID, currency, customerName, customerEmail string, start time.Time) (Object, error) {
	if b.err != nil {
		return nil, b.err
	}
	subscriber := Object{"name": Object{"given_name": customerName}, "email_address": customerEmail}
	body := Object{"plan_id": planID, "quantity": "1", "subscriber": subscriber}
	if !start.IsZero() {
		body["start_time"] = zulu(start)
	}
	override := Object{}
	if b.setupFee != nil {
		override["payment_preferences"] = Object{
			"auto_bill_outstanding":     true,
			"setup_fee":                 Object{"value": formatRat(b.setupFee, Decimals(currency)), "currency_code": currency},
			"setup_fee_failure_action":  "CONTINUE",
			"payment_failure_threshold": b.threshold(),
		}
	}
	if b.taxes != nil {
		override["taxes"] = b.taxes
	}
	if len(override) > 0 {
		body["plan"] = override
	}
	if b.shippingAddress != nil {
		subscriber["shipping_address"] = b.shippingAddress
	}
	if b.experience != nil {
		if context := b.experience.ForSubscription(); len(context) > 0 {
			body["application_context"] = context
		}
	}
	setIfNotEmpty(body, "custom_id", b.customID)

	return body, nil
}

// SubscriptionSetup is the result of SetupSubscription.
type SubscriptionSetup struct {
	*Subscription
	// BillingPlanID is the plan the subscription uses (created or existing).
	BillingPlanID string
	// ProductID is the product that was created or set, or "".
	ProductID string
}

func idOf(obj Object, what string) (string, error) {
	id, _ := obj["id"].(string)
	if id == "" {
		return "", decodeErrorf("Failed to add %s: no id in the response", what)
	}

	return id, nil
}

// SetupSubscription creates the product and plan when they are new, then the subscription for the
// customer, using the client's currency. Send the customer to Subscription.ApproveLink().
func (b *SubscriptionBuilder) SetupSubscription(ctx context.Context, client *Client, customerName, customerEmail string, start time.Time) (*SubscriptionSetup, error) {
	if b.err != nil {
		return nil, b.err
	}
	currency := client.Currency()
	productID := ""
	if b.product != nil {
		switch {
		case b.product.existing != "":
			productID = b.product.existing
		case b.plan != nil && b.plan.existing == "":
			body := Object{"name": b.product.name, "type": b.product.kind, "category": b.product.category}
			setIfNotEmpty(body, "description", b.product.description)
			product, err := client.CreateProduct(ctx, body)
			if err != nil {
				return nil, err
			}
			if productID, err = idOf(product, "product"); err != nil {
				return nil, err
			}
		}
	}
	var planID string
	switch {
	case b.plan == nil:
		return nil, invalidf("No billing plan set. Call AddBillingPlanByID() or a plan creation method first.")
	case b.plan.existing != "":
		planID = b.plan.existing
	default:
		if productID == "" {
			return nil, invalidf("No product set. Call AddProduct() or AddProductByID() first.")
		}
		body, err := b.PlanBody(productID, currency)
		if err != nil {
			return nil, err
		}
		plan, err := client.CreatePlan(ctx, body)
		if err != nil {
			return nil, err
		}
		if planID, err = idOf(plan, "billing plan"); err != nil {
			return nil, err
		}
	}
	body, err := b.SubscriptionBody(planID, currency, customerName, customerEmail, start)
	if err != nil {
		return nil, err
	}
	subscription, err := client.CreateSubscription(ctx, body)
	if err != nil {
		return nil, err
	}

	return &SubscriptionSetup{Subscription: subscription, BillingPlanID: planID, ProductID: productID}, nil
}

type pricingScheme struct {
	trial    bool
	sequence int // 0: find it
	price    *big.Rat
}

// PlanPricingUpdate changes the prices of a plan and finds the billing cycle sequences for you
// (BillingPlans\PricingSchemes). Methods chain; the first invalid input is reported by Process.
type PlanPricingUpdate struct {
	planID   string
	currency string
	schemes  []pricingScheme
	err      error
}

// NewPlanPricingUpdate returns an update for the plan.
func NewPlanPricingUpdate(planID string) *PlanPricingUpdate {
	return &PlanPricingUpdate{planID: planID}
}

// Currency sets the currency of the prices (default: the client's currency).
func (u *PlanPricingUpdate) Currency(currency string) *PlanPricingUpdate {
	u.currency = currency

	return u
}

// AddPricingScheme sets a new price (a decimal string) for the trial or the regular cycle. A zero
// sequence finds the cycle in the plan (the first unmatched trial cycle, or the regular one); 1 to 99 names it.
func (u *PlanPricingUpdate) AddPricingScheme(price string, trial bool, sequence int) *PlanPricingUpdate {
	if sequence < 0 || sequence > 99 {
		if u.err == nil {
			u.err = invalidf("Billing cycle sequence must be between 1 and 99, %d given.", sequence)
		}

		return u
	}
	rat, err := parseDecimal(price)
	if err != nil {
		if u.err == nil {
			u.err = err
		}

		return u
	}
	u.schemes = append(u.schemes, pricingScheme{trial, sequence, rat})

	return u
}

type resolvedScheme struct {
	sequence int
	price    *big.Rat
}

func (u *PlanPricingUpdate) resolve(plan Object) ([]resolvedScheme, error) {
	var trials []int
	regular := 0
	cycles, _ := plan["billing_cycles"].([]any)
	for _, item := range cycles {
		cycle, _ := item.(map[string]any)
		number, ok := cycle["sequence"].(float64)
		if !ok {
			continue
		}
		switch cycle["tenure_type"] {
		case "TRIAL":
			trials = append(trials, int(number))
		case "REGULAR":
			regular = int(number)
		}
	}
	slices.Sort(trials)
	out := make([]resolvedScheme, 0, len(u.schemes))
	for _, scheme := range u.schemes {
		sequence := scheme.sequence
		if sequence == 0 {
			if scheme.trial && len(trials) > 0 {
				sequence, trials = trials[0], trials[1:]
			} else if !scheme.trial {
				sequence = regular
			}
		}
		if sequence == 0 {
			kind := "regular"
			if scheme.trial {
				kind = "trial"
			}

			return nil, invalidf("The plan has no matching %s billing cycle for this price. Pass the billing cycle sequence to AddPricingScheme().", kind)
		}
		out = append(out, resolvedScheme{sequence, scheme.price})
	}

	return out, nil
}

// Process reads the plan when a sequence has to be found, and updates its pricing schemes.
func (u *PlanPricingUpdate) Process(ctx context.Context, client *Client) error {
	if u.err != nil {
		return u.err
	}
	currency := u.currency
	if currency == "" {
		currency = client.Currency()
	}
	currency = strings.ToUpper(currency)
	var plan Object
	for _, scheme := range u.schemes {
		if scheme.sequence == 0 {
			var err error
			if plan, err = client.ShowPlanDetails(ctx, u.planID); err != nil {
				return err
			}

			break
		}
	}
	resolved, err := u.resolve(plan)
	if err != nil {
		return err
	}
	pricing := make([]Object, len(resolved))
	for i, r := range resolved {
		pricing[i] = Object{
			"billing_cycle_sequence": r.sequence,
			"pricing_scheme": Object{
				"fixed_price": Object{"value": formatRat(r.price, Decimals(currency)), "currency_code": currency},
			},
		}
	}

	return client.UpdatePlanPricing(ctx, u.planID, pricing)
}
