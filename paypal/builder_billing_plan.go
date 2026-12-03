package paypal

import (
	"context"
	"math/big"
	"slices"
	"strings"
)

var validIntervals = []string{"DAY", "WEEK", "MONTH", "YEAR"}

func validateInterval(interval string) (string, error) {
	upper := strings.ToUpper(interval)
	if !slices.Contains(validIntervals, upper) {
		return "", invalidf("Interval unit must be one of: %s", strings.Join(validIntervals, ", "))
	}

	return upper, nil
}

type planCycle struct {
	trial         bool
	intervalUnit  string
	intervalCount int
	price         *big.Rat
	totalCycles   int
}

func (c planCycle) json(sequence int, currency string) Object {
	tenure := "REGULAR"
	if c.trial {
		tenure = "TRIAL"
	}

	return Object{
		"frequency":    Object{"interval_unit": c.intervalUnit, "interval_count": c.intervalCount},
		"tenure_type":  tenure,
		"sequence":     sequence,
		"total_cycles": c.totalCycles,
		"pricing_scheme": Object{
			"fixed_price": Object{"value": formatRat(c.price, Decimals(currency)), "currency_code": currency},
		},
	}
}

// BillingPlanBuilder builds a billing plan fluently (BillingPlanBuilder). Methods chain; the first
// invalid input is reported by Build and Create. Prices are decimal strings.
type BillingPlanBuilder struct {
	productID        string
	name             string
	description      string
	currency         string
	cycles           []planCycle
	setupFee         *big.Rat
	failureAction    string
	failureThreshold int
	taxes            Object
	err              error
}

// NewBillingPlanBuilder returns a builder with USD, CONTINUE on setup fee failure and a failure threshold of 3.
func NewBillingPlanBuilder() *BillingPlanBuilder {
	return &BillingPlanBuilder{currency: "USD", failureAction: "CONTINUE", failureThreshold: 3}
}

func (b *BillingPlanBuilder) fail(err error) *BillingPlanBuilder {
	if b.err == nil {
		b.err = err
	}

	return b
}

// ForProduct sets the catalog product id.
func (b *BillingPlanBuilder) ForProduct(productID string) *BillingPlanBuilder {
	b.productID = productID

	return b
}

// Named sets the name and description.
func (b *BillingPlanBuilder) Named(name, description string) *BillingPlanBuilder {
	b.name, b.description = name, description

	return b
}

// WithCurrency sets the currency of every price.
func (b *BillingPlanBuilder) WithCurrency(currency string) *BillingPlanBuilder {
	b.currency = strings.ToUpper(currency)

	return b
}

// WithFailureThreshold sets payment_failure_threshold.
func (b *BillingPlanBuilder) WithFailureThreshold(threshold int) *BillingPlanBuilder {
	b.failureThreshold = threshold

	return b
}

// WithSetupFee sets the setup fee and what happens when it fails: CONTINUE or CANCEL (CANCEL_SUBSCRIPTION is accepted).
func (b *BillingPlanBuilder) WithSetupFee(amount, failureAction string) *BillingPlanBuilder {
	if failureAction == "CANCEL_SUBSCRIPTION" {
		failureAction = "CANCEL"
	}
	if failureAction != "CONTINUE" && failureAction != "CANCEL" {
		return b.fail(invalidf("Failure action must be one of: CONTINUE, CANCEL"))
	}
	fee, err := parseDecimal(amount)
	if err != nil {
		return b.fail(err)
	}
	b.setupFee, b.failureAction = fee, failureAction

	return b
}

// WithTax sets a tax percentage (a decimal string such as "8.875") and whether prices include it.
func (b *BillingPlanBuilder) WithTax(percent string, inclusive bool) *BillingPlanBuilder {
	rat, err := parseDecimal(percent)
	if err != nil {
		return b.fail(err)
	}
	b.taxes = Object{"percentage": percentage(rat), "inclusive": inclusive}

	return b
}

func (b *BillingPlanBuilder) cycle(trial bool, interval string, count int, price string, totalCycles int) *BillingPlanBuilder {
	unit, err := validateInterval(interval)
	if err != nil {
		return b.fail(err)
	}
	rat, err := parseDecimal(price)
	if err != nil {
		return b.fail(err)
	}
	b.cycles = append(b.cycles, planCycle{trial, unit, count, rat, totalCycles})

	return b
}

// TrialCycle adds a trial billing cycle. interval is DAY, WEEK, MONTH or YEAR; totalCycles 0 means no end for regular cycles.
func (b *BillingPlanBuilder) TrialCycle(interval string, count int, price string, totalCycles int) *BillingPlanBuilder {
	return b.cycle(true, interval, count, price, totalCycles)
}

// RegularCycle adds a regular billing cycle.
func (b *BillingPlanBuilder) RegularCycle(interval string, count int, price string, totalCycles int) *BillingPlanBuilder {
	return b.cycle(false, interval, count, price, totalCycles)
}

// Daily adds a regular daily cycle.
func (b *BillingPlanBuilder) Daily(price string, totalCycles int) *BillingPlanBuilder {
	return b.RegularCycle("DAY", 1, price, totalCycles)
}

// Weekly adds a regular weekly cycle.
func (b *BillingPlanBuilder) Weekly(price string, totalCycles int) *BillingPlanBuilder {
	return b.RegularCycle("WEEK", 1, price, totalCycles)
}

// Monthly adds a regular monthly cycle.
func (b *BillingPlanBuilder) Monthly(price string, totalCycles int) *BillingPlanBuilder {
	return b.RegularCycle("MONTH", 1, price, totalCycles)
}

// Annual adds a regular yearly cycle.
func (b *BillingPlanBuilder) Annual(price string, totalCycles int) *BillingPlanBuilder {
	return b.RegularCycle("YEAR", 1, price, totalCycles)
}

// TrialDaily adds a trial daily cycle.
func (b *BillingPlanBuilder) TrialDaily(price string, totalCycles int) *BillingPlanBuilder {
	return b.TrialCycle("DAY", 1, price, totalCycles)
}

// TrialWeekly adds a trial weekly cycle.
func (b *BillingPlanBuilder) TrialWeekly(price string, totalCycles int) *BillingPlanBuilder {
	return b.TrialCycle("WEEK", 1, price, totalCycles)
}

// TrialMonthly adds a trial monthly cycle.
func (b *BillingPlanBuilder) TrialMonthly(price string, totalCycles int) *BillingPlanBuilder {
	return b.TrialCycle("MONTH", 1, price, totalCycles)
}

// TrialAnnual adds a trial yearly cycle.
func (b *BillingPlanBuilder) TrialAnnual(price string, totalCycles int) *BillingPlanBuilder {
	return b.TrialCycle("YEAR", 1, price, totalCycles)
}

// Build returns the plan body: trial cycles first, then regular ones, numbered from 1.
func (b *BillingPlanBuilder) Build() (Object, error) {
	if b.err != nil {
		return nil, b.err
	}
	ordered := make([]Object, 0, len(b.cycles))
	sequence := 0
	for _, trial := range []bool{true, false} {
		for _, cycle := range b.cycles {
			if cycle.trial == trial {
				sequence++
				ordered = append(ordered, cycle.json(sequence, b.currency))
			}
		}
	}
	preferences := Object{
		"auto_bill_outstanding":     true,
		"setup_fee_failure_action":  b.failureAction,
		"payment_failure_threshold": b.failureThreshold,
	}
	if b.setupFee != nil {
		preferences["setup_fee"] = Object{"value": formatRat(b.setupFee, Decimals(b.currency)), "currency_code": b.currency}
	}
	plan := Object{
		"product_id":          b.productID,
		"name":                b.name,
		"status":              "ACTIVE",
		"billing_cycles":      ordered,
		"payment_preferences": preferences,
	}
	setIfNotEmpty(plan, "description", b.description)
	if b.taxes != nil {
		plan["taxes"] = b.taxes
	}

	return plan, nil
}

// Create builds the plan and creates it through the client.
func (b *BillingPlanBuilder) Create(ctx context.Context, client *Client) (Object, error) {
	body, err := b.Build()
	if err != nil {
		return nil, err
	}

	return client.CreatePlan(ctx, body)
}
