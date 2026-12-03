package paypal

import (
	"context"
	"net/http"
)

// ShowAuthorizedPaymentDetails shows an authorized payment (GET /v2/payments/authorizations/{id}).
func (c *Client) ShowAuthorizedPaymentDetails(ctx context.Context, authorizationID string) (*Authorization, error) {
	var out Authorization
	if err := c.do(ctx, newRequest(http.MethodGet, "v2/payments/authorizations/"+seg(authorizationID)), &out); err != nil {
		return nil, err
	}

	return &out, nil
}

// CaptureAuthorizedPayment captures an authorized payment. The amount is a decimal string formatted for the
// handle's currency. Empty invoiceID and note are omitted.
func (c *Client) CaptureAuthorizedPayment(ctx context.Context, authorizationID, invoiceID, amount, note string, finalCapture bool) (*Capture, error) {
	money, err := c.money(amount)
	if err != nil {
		return nil, err
	}
	body := Object{"amount": money, "final_capture": finalCapture}
	setIfNotEmpty(body, "invoice_id", invoiceID)
	setIfNotEmpty(body, "note_to_payer", note)
	req, err := newRequest(http.MethodPost, "v2/payments/authorizations/"+seg(authorizationID)+"/capture").json(body)
	if err != nil {
		return nil, err
	}
	var out Capture
	if err := c.do(ctx, req, &out); err != nil {
		return nil, err
	}

	return &out, nil
}

func setIfNotEmpty(obj Object, key, value string) {
	if value != "" {
		obj[key] = value
	}
}

// ReauthorizeAuthorizedPayment reauthorizes an authorized payment for the amount.
func (c *Client) ReauthorizeAuthorizedPayment(ctx context.Context, authorizationID, amount string) (*Authorization, error) {
	money, err := c.money(amount)
	if err != nil {
		return nil, err
	}
	req, err := newRequest(http.MethodPost, "v2/payments/authorizations/"+seg(authorizationID)+"/reauthorize").json(Object{"amount": money})
	if err != nil {
		return nil, err
	}
	var out Authorization
	if err := c.do(ctx, req, &out); err != nil {
		return nil, err
	}

	return &out, nil
}

// VoidAuthorizedPayment voids an authorized payment.
func (c *Client) VoidAuthorizedPayment(ctx context.Context, authorizationID string) (Object, error) {
	return c.obj(ctx, newRequest(http.MethodPost, "v2/payments/authorizations/"+seg(authorizationID)+"/void"))
}

// ShowCapturedPaymentDetails shows a captured payment (GET /v2/payments/captures/{id}).
func (c *Client) ShowCapturedPaymentDetails(ctx context.Context, captureID string) (*Capture, error) {
	var out Capture
	if err := c.do(ctx, newRequest(http.MethodGet, "v2/payments/captures/"+seg(captureID)), &out); err != nil {
		return nil, err
	}

	return &out, nil
}

func (c *Client) refund(ctx context.Context, captureID string, body Object) (*Refund, error) {
	req, err := newRequest(http.MethodPost, "v2/payments/captures/"+seg(captureID)+"/refund").json(body)
	if err != nil {
		return nil, err
	}
	var out Refund
	if err := c.do(ctx, req, &out); err != nil {
		return nil, err
	}

	return &out, nil
}

// RefundCapturedPayment refunds part of a capture. The amount is a decimal string formatted for the
// handle's currency. Use WithIdempotencyKey on the handle to make a retry safe.
func (c *Client) RefundCapturedPayment(ctx context.Context, captureID, invoiceID, amount, note string) (*Refund, error) {
	money, err := c.money(amount)
	if err != nil {
		return nil, err
	}
	body := Object{"amount": money}
	setIfNotEmpty(body, "invoice_id", invoiceID)
	setIfNotEmpty(body, "note_to_payer", note)

	return c.refund(ctx, captureID, body)
}

// RefundCapturedPaymentInFull refunds the whole capture (no amount is sent).
func (c *Client) RefundCapturedPaymentInFull(ctx context.Context, captureID, invoiceID, note string) (*Refund, error) {
	body := Object{}
	setIfNotEmpty(body, "invoice_id", invoiceID)
	setIfNotEmpty(body, "note_to_payer", note)

	return c.refund(ctx, captureID, body)
}

// ShowRefundDetails shows a refund (GET /v2/payments/refunds/{id}).
func (c *Client) ShowRefundDetails(ctx context.Context, refundID string) (*Refund, error) {
	var out Refund
	if err := c.do(ctx, newRequest(http.MethodGet, "v2/payments/refunds/"+seg(refundID)), &out); err != nil {
		return nil, err
	}

	return &out, nil
}

// FindEligiblePaymentMethods finds the payment methods a buyer is eligible for. body may be nil (sends {}).
func (c *Client) FindEligiblePaymentMethods(ctx context.Context, body any) (Object, error) {
	req := newRequest(http.MethodPost, "v2/payments/find-eligible-methods")
	if body == nil {
		req.emptyObject()
	} else {
		var err error
		if req, err = req.json(body); err != nil {
			return nil, err
		}
	}

	return c.obj(ctx, req)
}
