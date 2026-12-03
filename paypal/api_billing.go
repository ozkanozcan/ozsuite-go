package paypal

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// zulu formats a time as PayPal expects it: 2006-01-02T15:04:05Z in UTC.
func zulu(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// ----------------------------------------------------------------------------------------------------
// Subscriptions
// https://developer.paypal.com/docs/api/subscriptions/v1/
// ----------------------------------------------------------------------------------------------------

// CreateSubscription creates a subscription (POST /v1/billing/subscriptions).
func (c *Client) CreateSubscription(ctx context.Context, body any) (*Subscription, error) {
	req, err := newRequest(http.MethodPost, "v1/billing/subscriptions").json(body)
	if err != nil {
		return nil, err
	}
	var out Subscription
	if err := c.do(ctx, req, &out); err != nil {
		return nil, err
	}

	return &out, nil
}

// UpdateSubscription patches a subscription with a JSON Patch array.
func (c *Client) UpdateSubscription(ctx context.Context, subscriptionID string, patch any) error {
	return c.callUnit(ctx, http.MethodPatch, "v1/billing/subscriptions/"+seg(subscriptionID), patch)
}

// ShowSubscriptionDetails shows a subscription. fields limits the answer (such as "last_failed_payment").
func (c *Client) ShowSubscriptionDetails(ctx context.Context, subscriptionID string, fields ...string) (*Subscription, error) {
	req := newRequest(http.MethodGet, "v1/billing/subscriptions/"+seg(subscriptionID)).qOpt("fields", strings.Join(fields, ","))
	var out Subscription
	if err := c.do(ctx, req, &out); err != nil {
		return nil, err
	}

	return &out, nil
}

func (c *Client) subscriptionAction(ctx context.Context, subscriptionID, action, reason string) error {
	return c.callUnit(ctx, http.MethodPost, "v1/billing/subscriptions/"+seg(subscriptionID)+"/"+action, Object{"reason": reason})
}

// ActivateSubscription activates a suspended subscription.
func (c *Client) ActivateSubscription(ctx context.Context, subscriptionID, reason string) error {
	return c.subscriptionAction(ctx, subscriptionID, "activate", reason)
}

// ReactivateSubscription is ActivateSubscription with the PHP default reason "Reactivating subscription" when reason is empty.
func (c *Client) ReactivateSubscription(ctx context.Context, subscriptionID, reason string) error {
	if reason == "" {
		reason = "Reactivating subscription"
	}

	return c.ActivateSubscription(ctx, subscriptionID, reason)
}

// CancelSubscription cancels a subscription.
func (c *Client) CancelSubscription(ctx context.Context, subscriptionID, reason string) error {
	return c.subscriptionAction(ctx, subscriptionID, "cancel", reason)
}

// SuspendSubscription suspends a subscription.
func (c *Client) SuspendSubscription(ctx context.Context, subscriptionID, reason string) error {
	return c.subscriptionAction(ctx, subscriptionID, "suspend", reason)
}

// IsSubscriptionActive reports whether the subscription status is ACTIVE.
func (c *Client) IsSubscriptionActive(ctx context.Context, subscriptionID string) (bool, error) {
	subscription, err := c.ShowSubscriptionDetails(ctx, subscriptionID)
	if err != nil {
		return false, err
	}

	return subscription.IsActive(), nil
}

// CaptureSubscriptionPayment captures the outstanding balance of a subscription.
func (c *Client) CaptureSubscriptionPayment(ctx context.Context, subscriptionID, note, amount string) (Object, error) {
	money, err := c.money(amount)
	if err != nil {
		return nil, err
	}
	body := Object{"note": note, "capture_type": "OUTSTANDING_BALANCE", "amount": money}

	return c.call(ctx, http.MethodPost, "v1/billing/subscriptions/"+seg(subscriptionID)+"/capture", body)
}

// ReviseSubscription revises the plan or quantity of a subscription.
func (c *Client) ReviseSubscription(ctx context.Context, subscriptionID string, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/billing/subscriptions/"+seg(subscriptionID)+"/revise", body)
}

// ListSubscriptionTransactions lists the transactions of a subscription. A zero end is now and a zero
// start is 720 hours (30 days) before end.
func (c *Client) ListSubscriptionTransactions(ctx context.Context, subscriptionID string, start, end time.Time) (Object, error) {
	if end.IsZero() {
		end = time.Now()
	}
	if start.IsZero() {
		start = end.Add(-720 * time.Hour)
	}
	req := newRequest(http.MethodGet, "v1/billing/subscriptions/"+seg(subscriptionID)+"/transactions").
		q("start_time", zulu(start)).q("end_time", zulu(end))

	return c.obj(ctx, req)
}

// ----------------------------------------------------------------------------------------------------
// Billing plans
// ----------------------------------------------------------------------------------------------------

// CreatePlan creates a billing plan (POST /v1/billing/plans). See BillingPlanBuilder.
func (c *Client) CreatePlan(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/billing/plans", body)
}

// ListPlans lists billing plans, paged by the handle (the page size is at most 20).
func (c *Client) ListPlans(ctx context.Context) (Object, error) {
	return c.obj(ctx, c.paged(newRequest(http.MethodGet, "v1/billing/plans"), 20))
}

// ListPlansForProduct lists the billing plans of a product.
func (c *Client) ListPlansForProduct(ctx context.Context, productID string) (Object, error) {
	return c.obj(ctx, c.paged(newRequest(http.MethodGet, "v1/billing/plans"), 20).q("product_id", productID))
}

// UpdatePlan patches a billing plan with a JSON Patch array.
func (c *Client) UpdatePlan(ctx context.Context, planID string, patch any) error {
	return c.callUnit(ctx, http.MethodPatch, "v1/billing/plans/"+seg(planID), patch)
}

// ShowPlanDetails shows a billing plan.
func (c *Client) ShowPlanDetails(ctx context.Context, planID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/billing/plans/"+seg(planID), nil)
}

// ActivatePlan activates a billing plan.
func (c *Client) ActivatePlan(ctx context.Context, planID string) error {
	return c.callUnit(ctx, http.MethodPost, "v1/billing/plans/"+seg(planID)+"/activate", nil)
}

// DeactivatePlan deactivates a billing plan.
func (c *Client) DeactivatePlan(ctx context.Context, planID string) error {
	return c.callUnit(ctx, http.MethodPost, "v1/billing/plans/"+seg(planID)+"/deactivate", nil)
}

// UpdatePlanPricing updates the pricing schemes of a plan. See PlanPricingUpdate.
func (c *Client) UpdatePlanPricing(ctx context.Context, planID string, pricingSchemes []Object) error {
	return c.callUnit(ctx, http.MethodPost, "v1/billing/plans/"+seg(planID)+"/update-pricing-schemes", Object{"pricing_schemes": pricingSchemes})
}

// ----------------------------------------------------------------------------------------------------
// Catalog products
// https://developer.paypal.com/docs/api/catalog-products/v1/
// ----------------------------------------------------------------------------------------------------

// CreateProduct creates a catalog product (POST /v1/catalogs/products).
func (c *Client) CreateProduct(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/catalogs/products", body)
}

// ListProducts lists catalog products, paged by the handle.
func (c *Client) ListProducts(ctx context.Context) (Object, error) {
	return c.obj(ctx, c.paged(newRequest(http.MethodGet, "v1/catalogs/products"), 0))
}

// UpdateProduct patches a catalog product with a JSON Patch array.
func (c *Client) UpdateProduct(ctx context.Context, productID string, patch any) error {
	return c.callUnit(ctx, http.MethodPatch, "v1/catalogs/products/"+seg(productID), patch)
}

// ShowProductDetails shows a catalog product.
func (c *Client) ShowProductDetails(ctx context.Context, productID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/catalogs/products/"+seg(productID), nil)
}

// ----------------------------------------------------------------------------------------------------
// Billing agreements (reference transactions, limited release)
// https://developer.paypal.com/api/limited-release/reference-transactions/v1/
// ----------------------------------------------------------------------------------------------------

// CreateBillingAgreementToken creates a billing agreement token.
func (c *Client) CreateBillingAgreementToken(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/billing-agreements/agreement-tokens", body)
}

// GetBillingAgreementTokenDetails shows a billing agreement token.
func (c *Client) GetBillingAgreementTokenDetails(ctx context.Context, tokenID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/billing-agreements/agreement-tokens/"+seg(tokenID), nil)
}

// CreateBillingAgreement creates a billing agreement from an approved token.
func (c *Client) CreateBillingAgreement(ctx context.Context, tokenID string) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/billing-agreements/agreements", Object{"token_id": tokenID})
}

// UpdateBillingAgreement patches a billing agreement with a JSON Patch array.
func (c *Client) UpdateBillingAgreement(ctx context.Context, agreementID string, patch any) error {
	return c.callUnit(ctx, http.MethodPatch, "v1/billing-agreements/agreements/"+seg(agreementID), patch)
}

// ShowBillingAgreementDetails shows a billing agreement.
func (c *Client) ShowBillingAgreementDetails(ctx context.Context, agreementID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/billing-agreements/agreements/"+seg(agreementID), nil)
}

// CancelBillingAgreement cancels a billing agreement.
func (c *Client) CancelBillingAgreement(ctx context.Context, agreementID string) error {
	return c.callUnit(ctx, http.MethodPost, "v1/billing-agreements/agreements/"+seg(agreementID)+"/cancel", nil)
}
