package mollie

import (
	"context"
	"net/http"
)

// Settlements, balances, profiles, organizations, permissions, payment links, the Webhooks API and
// terminals. https://docs.mollie.com/reference/settlements-api

// ListSettlements lists settlements: GET /v2/settlements.
func (c *Client) ListSettlements(ctx context.Context, q Query) (*Page[Settlement], error) {
	return list[Settlement](ctx, c, "v2/settlements", q)
}

// GetSettlement gets a settlement: GET /v2/settlements/{id}.
func (c *Client) GetSettlement(ctx context.Context, id string) (*Settlement, error) {
	return fetch[Settlement](ctx, c, "v2/settlements/"+seg(id), Query{})
}

// GetOpenSettlement gets the open settlement, collecting the current payments: GET /v2/settlements/open.
func (c *Client) GetOpenSettlement(ctx context.Context) (*Settlement, error) {
	return fetch[Settlement](ctx, c, "v2/settlements/open", Query{})
}

// GetNextSettlement gets the next settlement, to be paid out first: GET /v2/settlements/next.
func (c *Client) GetNextSettlement(ctx context.Context) (*Settlement, error) {
	return fetch[Settlement](ctx, c, "v2/settlements/next", Query{})
}

// ListSettlementPayments lists the payments of a settlement: GET /v2/settlements/{id}/payments.
func (c *Client) ListSettlementPayments(ctx context.Context, id string, q Query) (*Page[Payment], error) {
	return list[Payment](ctx, c, "v2/settlements/"+seg(id)+"/payments", q)
}

// ListSettlementRefunds lists the refunds of a settlement: GET /v2/settlements/{id}/refunds.
func (c *Client) ListSettlementRefunds(ctx context.Context, id string, q Query) (*Page[Refund], error) {
	return list[Refund](ctx, c, "v2/settlements/"+seg(id)+"/refunds", q)
}

// ListSettlementChargebacks lists the chargebacks of a settlement: GET /v2/settlements/{id}/chargebacks.
func (c *Client) ListSettlementChargebacks(ctx context.Context, id string, q Query) (*Page[Chargeback], error) {
	return list[Chargeback](ctx, c, "v2/settlements/"+seg(id)+"/chargebacks", q)
}

// ListSettlementCaptures lists the captures of a settlement: GET /v2/settlements/{id}/captures.
func (c *Client) ListSettlementCaptures(ctx context.Context, id string, q Query) (*Page[Capture], error) {
	return list[Capture](ctx, c, "v2/settlements/"+seg(id)+"/captures", q)
}

// ListBalances lists balances: GET /v2/balances. https://docs.mollie.com/reference/balances-api
func (c *Client) ListBalances(ctx context.Context, q Query) (*Page[Balance], error) {
	return list[Balance](ctx, c, "v2/balances", q)
}

// GetBalance gets a balance: GET /v2/balances/{id}.
func (c *Client) GetBalance(ctx context.Context, id string) (*Balance, error) {
	return fetch[Balance](ctx, c, "v2/balances/"+seg(id), Query{})
}

// GetPrimaryBalance gets the primary balance: GET /v2/balances/primary.
func (c *Client) GetPrimaryBalance(ctx context.Context) (*Balance, error) {
	return fetch[Balance](ctx, c, "v2/balances/primary", Query{})
}

// GetBalanceReport gets a report of a balance: GET /v2/balances/{id}/report. Pass from, until and
// optionally grouping through the query.
func (c *Client) GetBalanceReport(ctx context.Context, id string, q Query) (Object, error) {
	out, err := fetch[Object](ctx, c, "v2/balances/"+seg(id)+"/report", q)
	if err != nil {
		return nil, err
	}

	return *out, nil
}

// ListBalanceTransactions lists the movements of a balance: GET /v2/balances/{id}/transactions.
func (c *Client) ListBalanceTransactions(ctx context.Context, id string, q Query) (*Page[Object], error) {
	return list[Object](ctx, c, "v2/balances/"+seg(id)+"/transactions", q)
}

// CreateProfile creates a profile: POST /v2/profiles (OAuth profiles.write).
func (c *Client) CreateProfile(ctx context.Context, body any) (*Profile, error) {
	return create[Profile](ctx, c, "v2/profiles", body)
}

// GetProfile gets a profile: GET /v2/profiles/{id}.
func (c *Client) GetProfile(ctx context.Context, id string) (*Profile, error) {
	return fetch[Profile](ctx, c, "v2/profiles/"+seg(id), Query{})
}

// GetCurrentProfile gets the profile of the API key: GET /v2/profiles/me.
func (c *Client) GetCurrentProfile(ctx context.Context) (*Profile, error) {
	return fetch[Profile](ctx, c, "v2/profiles/me", Query{})
}

// ListProfiles lists profiles: GET /v2/profiles.
func (c *Client) ListProfiles(ctx context.Context, q Query) (*Page[Profile], error) {
	return list[Profile](ctx, c, "v2/profiles", q)
}

// UpdateProfile updates a profile: PATCH /v2/profiles/{id}.
func (c *Client) UpdateProfile(ctx context.Context, id string, body any) (*Profile, error) {
	return patch[Profile](ctx, c, "v2/profiles/"+seg(id), body)
}

// DeleteProfile deletes a profile: DELETE /v2/profiles/{id}.
func (c *Client) DeleteProfile(ctx context.Context, id string) error {
	return remove(ctx, c, "v2/profiles/"+seg(id))
}

// EnableMethod enables a payment method on a profile: POST /v2/profiles/{id}/methods/{method}.
func (c *Client) EnableMethod(ctx context.Context, profileID, method string) (*Method, error) {
	return create[Method](ctx, c, "v2/profiles/"+seg(profileID)+"/methods/"+seg(method), Object{})
}

// DisableMethod disables a payment method on a profile: DELETE /v2/profiles/{id}/methods/{method}.
func (c *Client) DisableMethod(ctx context.Context, profileID, method string) error {
	return remove(ctx, c, "v2/profiles/"+seg(profileID)+"/methods/"+seg(method))
}

// GetCurrentOrganization gets the organization of the access token: GET /v2/organizations/me.
func (c *Client) GetCurrentOrganization(ctx context.Context) (*Organization, error) {
	return fetch[Organization](ctx, c, "v2/organizations/me", Query{})
}

// GetOrganization gets an organization: GET /v2/organizations/{id}.
func (c *Client) GetOrganization(ctx context.Context, id string) (*Organization, error) {
	return fetch[Organization](ctx, c, "v2/organizations/"+seg(id), Query{})
}

// ListPermissions lists the permissions of the access token: GET /v2/permissions.
func (c *Client) ListPermissions(ctx context.Context) (*Page[Permission], error) {
	return list[Permission](ctx, c, "v2/permissions", Query{})
}

// GetPermission gets one permission: GET /v2/permissions/{id}.
func (c *Client) GetPermission(ctx context.Context, id string) (*Permission, error) {
	return fetch[Permission](ctx, c, "v2/permissions/"+seg(id), Query{})
}

// HasPermission reports whether the access token holds a permission, such as webhooks.write.
func (c *Client) HasPermission(ctx context.Context, id string) (bool, error) {
	page, err := c.ListPermissions(ctx)
	if err != nil {
		return false, err
	}
	for _, p := range page.Items {
		if p.ID == id && p.Granted {
			return true, nil
		}
	}

	return false, nil
}

// CreatePaymentLink creates a payment link: POST /v2/payment-links.
func (c *Client) CreatePaymentLink(ctx context.Context, body any) (*PaymentLink, error) {
	return create[PaymentLink](ctx, c, "v2/payment-links", body)
}

// GetPaymentLink gets a payment link: GET /v2/payment-links/{id}.
func (c *Client) GetPaymentLink(ctx context.Context, id string) (*PaymentLink, error) {
	return fetch[PaymentLink](ctx, c, "v2/payment-links/"+seg(id), Query{})
}

// ListPaymentLinks lists payment links: GET /v2/payment-links.
func (c *Client) ListPaymentLinks(ctx context.Context, q Query) (*Page[PaymentLink], error) {
	return list[PaymentLink](ctx, c, "v2/payment-links", q)
}

// UpdatePaymentLink updates a payment link: PATCH /v2/payment-links/{id}.
func (c *Client) UpdatePaymentLink(ctx context.Context, id string, body any) (*PaymentLink, error) {
	return patch[PaymentLink](ctx, c, "v2/payment-links/"+seg(id), body)
}

// DeletePaymentLink deletes a payment link: DELETE /v2/payment-links/{id}.
func (c *Client) DeletePaymentLink(ctx context.Context, id string) error {
	return remove(ctx, c, "v2/payment-links/"+seg(id))
}

// ListPaymentLinkPayments lists the payments made through a link: GET /v2/payment-links/{id}/payments.
func (c *Client) ListPaymentLinkPayments(ctx context.Context, id string, q Query) (*Page[Payment], error) {
	return list[Payment](ctx, c, "v2/payment-links/"+seg(id)+"/payments", q)
}

// CreateWebhook creates a webhook subscription: POST /v2/webhooks. The answer carries the signing
// secret (WebhookSubscription.WebhookSecret) once; store it as MOLLIE_WEBHOOK_SIGNING_SECRETS.
func (c *Client) CreateWebhook(ctx context.Context, body any) (*WebhookSubscription, error) {
	return create[WebhookSubscription](ctx, c, "v2/webhooks", body)
}

// GetWebhook gets a webhook subscription: GET /v2/webhooks/{id}.
func (c *Client) GetWebhook(ctx context.Context, id string) (*WebhookSubscription, error) {
	return fetch[WebhookSubscription](ctx, c, "v2/webhooks/"+seg(id), Query{})
}

// ListWebhooks lists webhook subscriptions: GET /v2/webhooks.
func (c *Client) ListWebhooks(ctx context.Context, q Query) (*Page[WebhookSubscription], error) {
	return list[WebhookSubscription](ctx, c, "v2/webhooks", q)
}

// UpdateWebhook updates a webhook subscription: PATCH /v2/webhooks/{id}.
func (c *Client) UpdateWebhook(ctx context.Context, id string, body any) (*WebhookSubscription, error) {
	return patch[WebhookSubscription](ctx, c, "v2/webhooks/"+seg(id), body)
}

// DeleteWebhook deletes a webhook subscription: DELETE /v2/webhooks/{id}.
func (c *Client) DeleteWebhook(ctx context.Context, id string) error {
	return remove(ctx, c, "v2/webhooks/"+seg(id))
}

// TestWebhook asks Mollie to send a test event to a webhook: POST /v2/webhooks/{id}/ping (202).
func (c *Client) TestWebhook(ctx context.Context, id string) error {
	_, err := c.do(ctx, request{method: http.MethodPost, path: "v2/webhooks/" + seg(id) + "/ping", body: Object{}})

	return err
}

// ListTerminals lists terminals: GET /v2/terminals. https://docs.mollie.com/reference/terminals-api
func (c *Client) ListTerminals(ctx context.Context, q Query) (*Page[Terminal], error) {
	return list[Terminal](ctx, c, "v2/terminals", q)
}

// GetTerminal gets a terminal: GET /v2/terminals/{id}.
func (c *Client) GetTerminal(ctx context.Context, id string) (*Terminal, error) {
	return fetch[Terminal](ctx, c, "v2/terminals/"+seg(id), Query{})
}
