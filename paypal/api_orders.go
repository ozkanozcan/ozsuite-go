package paypal

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// toObject converts a body (a struct, a map or JSON) into an Object.
func toObject(body any) (Object, error) {
	if body == nil {
		return Object{}, nil
	}
	if obj, ok := body.(Object); ok {
		return obj, nil
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, invalidf("%v", err)
	}
	var out Object
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, invalidf("The body must be a JSON object.")
	}
	if out == nil {
		out = Object{}
	}

	return out, nil
}

// call sends a request with an optional JSON body and returns the answer as an Object.
func (c *Client) call(ctx context.Context, method, path string, body any) (Object, error) {
	req := newRequest(method, path)
	if body != nil {
		var err error
		if req, err = req.json(body); err != nil {
			return nil, err
		}
	}

	return c.obj(ctx, req)
}

// callUnit is call for endpoints that answer 204 No Content.
func (c *Client) callUnit(ctx context.Context, method, path string, body any) error {
	req := newRequest(method, path)
	if body != nil {
		var err error
		if req, err = req.json(body); err != nil {
			return err
		}
	}

	return c.unit(ctx, req)
}

// CreateOrder creates an order (POST /v2/checkout/orders). The body is a *CreateOrderRequest, an Object or any JSON object.
func (c *Client) CreateOrder(ctx context.Context, body any) (*Order, error) {
	obj, err := toObject(body)
	if err != nil {
		return nil, err
	}
	req, err := newRequest(http.MethodPost, "v2/checkout/orders").json(obj)
	if err != nil {
		return nil, err
	}
	var order Order
	if err := c.do(ctx, req, &order); err != nil {
		return nil, err
	}

	return &order, nil
}

// CreateOrderWithPaymentSource creates an order with a payment source (the PHP createOrder helper). The
// call carries an idempotency key (a generated one unless the handle has one), so it is safe to retry.
func (c *Client) CreateOrderWithPaymentSource(ctx context.Context, body any, source *PaymentSource) (*Order, error) {
	obj, err := toObject(body)
	if err != nil {
		return nil, err
	}
	built, err := source.Build()
	if err != nil {
		return nil, err
	}
	if len(built) == 0 {
		return c.CreateOrder(ctx, obj)
	}
	obj = copyObject(obj)
	obj["payment_source"] = built

	return c.withKey().CreateOrder(ctx, obj)
}

func copyObject(obj Object) Object {
	out := make(Object, len(obj)+1)
	for k, v := range obj {
		out[k] = v
	}

	return out
}

// ShowOrderDetails shows an order (GET /v2/checkout/orders/{id}). fields limits the answer (such as "payment_source").
func (c *Client) ShowOrderDetails(ctx context.Context, orderID string, fields ...string) (*Order, error) {
	req := newRequest(http.MethodGet, "v2/checkout/orders/"+seg(orderID)).qOpt("fields", strings.Join(fields, ","))
	var order Order
	if err := c.do(ctx, req, &order); err != nil {
		return nil, err
	}

	return &order, nil
}

// UpdateOrder patches an order. The patch is a JSON Patch array.
func (c *Client) UpdateOrder(ctx context.Context, orderID string, patch any) error {
	req, err := newRequest(http.MethodPatch, "v2/checkout/orders/"+seg(orderID)).json(patch)
	if err != nil {
		return err
	}

	return c.unit(ctx, req)
}

// ConfirmOrder confirms a payment source (POST /v2/checkout/orders/{id}/confirm-payment-source).
func (c *Client) ConfirmOrder(ctx context.Context, orderID string, body any) (*Order, error) {
	obj, err := toObject(body)
	if err != nil {
		return nil, err
	}
	req, err := newRequest(http.MethodPost, "v2/checkout/orders/"+seg(orderID)+"/confirm-payment-source").json(obj)
	if err != nil {
		return nil, err
	}
	var order Order
	if err := c.do(ctx, req, &order); err != nil {
		return nil, err
	}

	return &order, nil
}

// SetupOrderConfirmation confirms an order with a payment source and an optional processing_instruction.
func (c *Client) SetupOrderConfirmation(ctx context.Context, orderID string, source *PaymentSource, processingInstruction string) (*Order, error) {
	built, err := source.Build()
	if err != nil {
		return nil, err
	}
	body := Object{"payment_source": built}
	if processingInstruction != "" {
		body["processing_instruction"] = processingInstruction
	}

	return c.ConfirmOrder(ctx, orderID, body)
}

func (c *Client) orderAction(ctx context.Context, orderID, action string, body any) (*Order, error) {
	req := newRequest(http.MethodPost, "v2/checkout/orders/"+seg(orderID)+"/"+action)
	if body == nil {
		req.emptyObject()
	} else {
		obj, err := toObject(body)
		if err != nil {
			return nil, err
		}
		if req, err = req.json(obj); err != nil {
			return nil, err
		}
	}
	var order Order
	if err := c.do(ctx, req, &order); err != nil {
		return nil, err
	}

	return &order, nil
}

// AuthorizePaymentOrder authorizes the payment of an approved order. body may be nil (sends {}).
func (c *Client) AuthorizePaymentOrder(ctx context.Context, orderID string, body any) (*Order, error) {
	return c.orderAction(ctx, orderID, "authorize", body)
}

// CapturePaymentOrder captures the payment of an approved order. body may be nil (sends {}).
// Use WithIdempotencyKey on the handle to make a retry safe.
func (c *Client) CapturePaymentOrder(ctx context.Context, orderID string, body any) (*Order, error) {
	return c.orderAction(ctx, orderID, "capture", body)
}

// AddTrackingForOrder adds tracking information to an order (POST /v2/checkout/orders/{id}/track).
func (c *Client) AddTrackingForOrder(ctx context.Context, orderID string, body any) (*Order, error) {
	req, err := newRequest(http.MethodPost, "v2/checkout/orders/"+seg(orderID)+"/track").json(body)
	if err != nil {
		return nil, err
	}
	var order Order
	if err := c.do(ctx, req, &order); err != nil {
		return nil, err
	}

	return &order, nil
}

// UpdateTrackingForOrder patches the tracker of an order with a JSON Patch array.
func (c *Client) UpdateTrackingForOrder(ctx context.Context, orderID, trackerID string, patch any) error {
	req, err := newRequest(http.MethodPatch, "v2/checkout/orders/"+seg(orderID)+"/trackers/"+seg(trackerID)).json(patch)
	if err != nil {
		return err
	}

	return c.unit(ctx, req)
}

// CancelTrackingForOrder cancels the tracker of an order.
func (c *Client) CancelTrackingForOrder(ctx context.Context, orderID, trackerID string) error {
	patch := []Object{{"op": "replace", "path": "/status", "value": "CANCELLED"}}

	return c.UpdateTrackingForOrder(ctx, orderID, trackerID, patch)
}
