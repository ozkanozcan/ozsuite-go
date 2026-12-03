package paypal

import (
	"context"
	"net/http"
	"strconv"
)

// ----------------------------------------------------------------------------------------------------
// Payment method tokens v3 (vault)
// https://developer.paypal.com/docs/api/payment-tokens/v3/
// ----------------------------------------------------------------------------------------------------

// CreatePaymentSourceToken creates a payment token from a setup token or a payment source.
func (c *Client) CreatePaymentSourceToken(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v3/vault/payment-tokens", body)
}

// ListPaymentSourceTokens lists the payment tokens of a customer.
func (c *Client) ListPaymentSourceTokens(ctx context.Context, customerID string, page, pageSize int, totals bool) (Object, error) {
	if customerID == "" {
		return nil, invalidf("A customer ID must be set before listing payment tokens.")
	}
	req := newRequest(http.MethodGet, "v3/vault/payment-tokens").
		q("customer_id", customerID).
		q("page", strconv.Itoa(max(page, 1))).
		q("page_size", strconv.Itoa(max(pageSize, 1))).
		qBool("total_required", totals)

	return c.obj(ctx, req)
}

// ShowPaymentSourceTokenDetails shows a payment token.
func (c *Client) ShowPaymentSourceTokenDetails(ctx context.Context, token string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v3/vault/payment-tokens/"+seg(token), nil)
}

// DeletePaymentSourceToken deletes a payment token.
func (c *Client) DeletePaymentSourceToken(ctx context.Context, token string) error {
	return c.callUnit(ctx, http.MethodDelete, "v3/vault/payment-tokens/"+seg(token), nil)
}

// CreatePaymentSetupToken creates a setup token.
func (c *Client) CreatePaymentSetupToken(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v3/vault/setup-tokens", body)
}

// ShowPaymentSetupTokenDetails shows a setup token.
func (c *Client) ShowPaymentSetupTokenDetails(ctx context.Context, token string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v3/vault/setup-tokens/"+seg(token), nil)
}

// DeletePaymentSetupToken deletes a setup token.
func (c *Client) DeletePaymentSetupToken(ctx context.Context, token string) error {
	return c.callUnit(ctx, http.MethodDelete, "v3/vault/setup-tokens/"+seg(token), nil)
}

// SendPaymentMethodRequest vaults a payment source as a setup token (setupToken true) or a payment token.
func (c *Client) SendPaymentMethodRequest(ctx context.Context, source *PaymentSource, setupToken bool) (Object, error) {
	if source.err != nil {
		return nil, source.err
	}
	payload := source.tokenPayload()
	if setupToken {
		return c.CreatePaymentSetupToken(ctx, payload)
	}

	return c.CreatePaymentSourceToken(ctx, payload)
}

// ----------------------------------------------------------------------------------------------------
// Payment experience web profiles
// https://developer.paypal.com/docs/api/payment-experience/v1/
// ----------------------------------------------------------------------------------------------------

// ListWebExperienceProfiles lists the web experience profiles.
func (c *Client) ListWebExperienceProfiles(ctx context.Context) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/payment-experience/web-profiles", nil)
}

// CreateWebExperienceProfile creates a web experience profile. The call carries an idempotency key (a
// generated one unless the handle has one).
func (c *Client) CreateWebExperienceProfile(ctx context.Context, body any) (Object, error) {
	return c.withKey().call(ctx, http.MethodPost, "v1/payment-experience/web-profiles", body)
}

// DeleteWebExperienceProfile deletes a web experience profile.
func (c *Client) DeleteWebExperienceProfile(ctx context.Context, profileID string) error {
	return c.callUnit(ctx, http.MethodDelete, "v1/payment-experience/web-profiles/"+seg(profileID), nil)
}

// PatchWebExperienceProfile patches a web experience profile with a JSON Patch array.
func (c *Client) PatchWebExperienceProfile(ctx context.Context, profileID string, patch any) error {
	return c.callUnit(ctx, http.MethodPatch, "v1/payment-experience/web-profiles/"+seg(profileID), patch)
}

// UpdateWebExperienceProfile replaces a web experience profile (PUT).
func (c *Client) UpdateWebExperienceProfile(ctx context.Context, profileID string, body any) error {
	return c.callUnit(ctx, http.MethodPut, "v1/payment-experience/web-profiles/"+seg(profileID), body)
}

// ShowWebExperienceProfileDetails shows a web experience profile.
func (c *Client) ShowWebExperienceProfileDetails(ctx context.Context, profileID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/payment-experience/web-profiles/"+seg(profileID), nil)
}
