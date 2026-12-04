package mollie

import "context"

// Payments, refunds, captures, chargebacks and methods.
// https://docs.mollie.com/reference/payments-api

// CreatePayment creates a payment: POST /v2/payments. Redirect the customer to Payment.CheckoutURL.
func (c *Client) CreatePayment(ctx context.Context, body any) (*Payment, error) {
	return create[Payment](ctx, c, "v2/payments", body)
}

// GetPayment gets a payment: GET /v2/payments/{id}.
func (c *Client) GetPayment(ctx context.Context, id string) (*Payment, error) {
	return c.GetPaymentWith(ctx, id, Query{})
}

// GetPaymentWith gets a payment with query parameters, such as NewQuery().Embed("refunds").
func (c *Client) GetPaymentWith(ctx context.Context, id string, q Query) (*Payment, error) {
	return fetch[Payment](ctx, c, "v2/payments/"+seg(id), q)
}

// ListPayments lists payments: GET /v2/payments.
func (c *Client) ListPayments(ctx context.Context, q Query) (*Page[Payment], error) {
	return list[Payment](ctx, c, "v2/payments", q)
}

// UpdatePayment updates a payment: PATCH /v2/payments/{id}.
func (c *Client) UpdatePayment(ctx context.Context, id string, body any) (*Payment, error) {
	return patch[Payment](ctx, c, "v2/payments/"+seg(id), body)
}

// CancelPayment cancels a payment: DELETE /v2/payments/{id}. Only cancelable payments qualify.
func (c *Client) CancelPayment(ctx context.Context, id string) (*Payment, error) {
	return removeJSON[Payment](ctx, c, "v2/payments/"+seg(id))
}

// ReleaseAuthorization releases the authorization of a payment: POST /v2/payments/{id}/release-authorization.
func (c *Client) ReleaseAuthorization(ctx context.Context, id string) error {
	_, err := create[Object](ctx, c, "v2/payments/"+seg(id)+"/release-authorization", Object{})

	return err
}

// CreateRefund refunds a payment: POST /v2/payments/{id}/refunds.
func (c *Client) CreateRefund(ctx context.Context, paymentID string, body any) (*Refund, error) {
	return create[Refund](ctx, c, "v2/payments/"+seg(paymentID)+"/refunds", body)
}

// GetRefund gets a refund: GET /v2/payments/{paymentId}/refunds/{id}.
func (c *Client) GetRefund(ctx context.Context, paymentID, id string) (*Refund, error) {
	return fetch[Refund](ctx, c, "v2/payments/"+seg(paymentID)+"/refunds/"+seg(id), Query{})
}

// ListRefunds lists the refunds of a payment: GET /v2/payments/{id}/refunds.
func (c *Client) ListRefunds(ctx context.Context, paymentID string, q Query) (*Page[Refund], error) {
	return list[Refund](ctx, c, "v2/payments/"+seg(paymentID)+"/refunds", q)
}

// ListAllRefunds lists all refunds of the account: GET /v2/refunds.
func (c *Client) ListAllRefunds(ctx context.Context, q Query) (*Page[Refund], error) {
	return list[Refund](ctx, c, "v2/refunds", q)
}

// CancelRefund cancels a queued or pending refund: DELETE /v2/payments/{paymentId}/refunds/{id}.
func (c *Client) CancelRefund(ctx context.Context, paymentID, id string) error {
	return remove(ctx, c, "v2/payments/"+seg(paymentID)+"/refunds/"+seg(id))
}

// CreateCapture captures an authorized payment: POST /v2/payments/{id}/captures.
func (c *Client) CreateCapture(ctx context.Context, paymentID string, body any) (*Capture, error) {
	return create[Capture](ctx, c, "v2/payments/"+seg(paymentID)+"/captures", body)
}

// GetCapture gets a capture: GET /v2/payments/{paymentId}/captures/{id}.
func (c *Client) GetCapture(ctx context.Context, paymentID, id string) (*Capture, error) {
	return fetch[Capture](ctx, c, "v2/payments/"+seg(paymentID)+"/captures/"+seg(id), Query{})
}

// ListCaptures lists the captures of a payment: GET /v2/payments/{id}/captures.
func (c *Client) ListCaptures(ctx context.Context, paymentID string, q Query) (*Page[Capture], error) {
	return list[Capture](ctx, c, "v2/payments/"+seg(paymentID)+"/captures", q)
}

// GetChargeback gets a chargeback: GET /v2/payments/{paymentId}/chargebacks/{id}.
func (c *Client) GetChargeback(ctx context.Context, paymentID, id string) (*Chargeback, error) {
	return fetch[Chargeback](ctx, c, "v2/payments/"+seg(paymentID)+"/chargebacks/"+seg(id), Query{})
}

// ListChargebacks lists the chargebacks of a payment: GET /v2/payments/{id}/chargebacks.
func (c *Client) ListChargebacks(ctx context.Context, paymentID string, q Query) (*Page[Chargeback], error) {
	return list[Chargeback](ctx, c, "v2/payments/"+seg(paymentID)+"/chargebacks", q)
}

// ListAllChargebacks lists all chargebacks of the account: GET /v2/chargebacks.
func (c *Client) ListAllChargebacks(ctx context.Context, q Query) (*Page[Chargeback], error) {
	return list[Chargeback](ctx, c, "v2/chargebacks", q)
}

// ListMethods lists the methods active on the profile: GET /v2/methods. Filter with
// With("amount[value]", ...), sequenceType, locale, billingCountry, include=issuers,pricing.
func (c *Client) ListMethods(ctx context.Context, q Query) (*Page[Method], error) {
	return list[Method](ctx, c, "v2/methods", q)
}

// ListAllMethods lists every method Mollie offers, active or not: GET /v2/methods/all.
func (c *Client) ListAllMethods(ctx context.Context, q Query) (*Page[Method], error) {
	return list[Method](ctx, c, "v2/methods/all", q)
}

// GetMethod gets one method: GET /v2/methods/{id}.
func (c *Client) GetMethod(ctx context.Context, id string, q Query) (*Method, error) {
	return fetch[Method](ctx, c, "v2/methods/"+seg(id), q)
}
