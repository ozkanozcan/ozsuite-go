package mollie

import (
	"context"
	"net/http"
)

// The Orders API and its shipments. Mollie no longer recommends the Orders API (use payments with
// lines), but existing integrations still use it. https://docs.mollie.com/reference/orders-api

// CreateOrder creates an order: POST /v2/orders.
func (c *Client) CreateOrder(ctx context.Context, body any) (*Order, error) {
	return create[Order](ctx, c, "v2/orders", body)
}

// GetOrder gets an order: GET /v2/orders/{id} (NewQuery().Embed("payments") embeds payments).
func (c *Client) GetOrder(ctx context.Context, id string, q Query) (*Order, error) {
	return fetch[Order](ctx, c, "v2/orders/"+seg(id), q)
}

// ListOrders lists orders: GET /v2/orders.
func (c *Client) ListOrders(ctx context.Context, q Query) (*Page[Order], error) {
	return list[Order](ctx, c, "v2/orders", q)
}

// UpdateOrder updates an order: PATCH /v2/orders/{id}.
func (c *Client) UpdateOrder(ctx context.Context, id string, body any) (*Order, error) {
	return patch[Order](ctx, c, "v2/orders/"+seg(id), body)
}

// CancelOrder cancels an order: DELETE /v2/orders/{id}.
func (c *Client) CancelOrder(ctx context.Context, id string) (*Order, error) {
	return removeJSON[Order](ctx, c, "v2/orders/"+seg(id))
}

// UpdateOrderLine updates one order line: PATCH /v2/orders/{orderId}/lines/{lineId}.
func (c *Client) UpdateOrderLine(ctx context.Context, orderID, lineID string, body any) (*Order, error) {
	return patch[Order](ctx, c, "v2/orders/"+seg(orderID)+"/lines/"+seg(lineID), body)
}

// CancelOrderLines cancels order lines: DELETE /v2/orders/{id}/lines with {"lines":[{"id":...}]}.
func (c *Client) CancelOrderLines(ctx context.Context, orderID string, body any) error {
	_, err := c.do(ctx, request{method: http.MethodDelete, path: "v2/orders/" + seg(orderID) + "/lines", body: body})

	return err
}

// CreateOrderPayment pays an order again with another method: POST /v2/orders/{id}/payments.
func (c *Client) CreateOrderPayment(ctx context.Context, orderID string, body any) (*Payment, error) {
	return create[Payment](ctx, c, "v2/orders/"+seg(orderID)+"/payments", body)
}

// CreateOrderRefund refunds order lines: POST /v2/orders/{id}/refunds.
func (c *Client) CreateOrderRefund(ctx context.Context, orderID string, body any) (*Refund, error) {
	return create[Refund](ctx, c, "v2/orders/"+seg(orderID)+"/refunds", body)
}

// ListOrderRefunds lists the refunds of an order: GET /v2/orders/{id}/refunds.
func (c *Client) ListOrderRefunds(ctx context.Context, orderID string, q Query) (*Page[Refund], error) {
	return list[Refund](ctx, c, "v2/orders/"+seg(orderID)+"/refunds", q)
}

// CreateShipment ships order lines (this captures authorized payments): POST /v2/orders/{id}/shipments.
func (c *Client) CreateShipment(ctx context.Context, orderID string, body any) (*Shipment, error) {
	return create[Shipment](ctx, c, "v2/orders/"+seg(orderID)+"/shipments", body)
}

// GetShipment gets a shipment: GET /v2/orders/{orderId}/shipments/{id}.
func (c *Client) GetShipment(ctx context.Context, orderID, id string) (*Shipment, error) {
	return fetch[Shipment](ctx, c, "v2/orders/"+seg(orderID)+"/shipments/"+seg(id), Query{})
}

// ListShipments lists the shipments of an order: GET /v2/orders/{id}/shipments.
func (c *Client) ListShipments(ctx context.Context, orderID string, q Query) (*Page[Shipment], error) {
	return list[Shipment](ctx, c, "v2/orders/"+seg(orderID)+"/shipments", q)
}

// UpdateShipment updates the tracking of a shipment: PATCH /v2/orders/{orderId}/shipments/{id}.
func (c *Client) UpdateShipment(ctx context.Context, orderID, id string, body any) (*Shipment, error) {
	return patch[Shipment](ctx, c, "v2/orders/"+seg(orderID)+"/shipments/"+seg(id), body)
}
