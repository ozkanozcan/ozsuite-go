package mollie

import "context"

// Customers, mandates and subscriptions (recurring payments).
// https://docs.mollie.com/reference/customers-api

// CreateCustomer creates a customer: POST /v2/customers.
func (c *Client) CreateCustomer(ctx context.Context, body any) (*Customer, error) {
	return create[Customer](ctx, c, "v2/customers", body)
}

// GetCustomer gets a customer: GET /v2/customers/{id}.
func (c *Client) GetCustomer(ctx context.Context, id string) (*Customer, error) {
	return fetch[Customer](ctx, c, "v2/customers/"+seg(id), Query{})
}

// ListCustomers lists customers: GET /v2/customers.
func (c *Client) ListCustomers(ctx context.Context, q Query) (*Page[Customer], error) {
	return list[Customer](ctx, c, "v2/customers", q)
}

// UpdateCustomer updates a customer: PATCH /v2/customers/{id}.
func (c *Client) UpdateCustomer(ctx context.Context, id string, body any) (*Customer, error) {
	return patch[Customer](ctx, c, "v2/customers/"+seg(id), body)
}

// DeleteCustomer deletes a customer with its mandates and subscriptions: DELETE /v2/customers/{id}.
func (c *Client) DeleteCustomer(ctx context.Context, id string) error {
	return remove(ctx, c, "v2/customers/"+seg(id))
}

// CreateCustomerPayment creates a payment for a customer: POST /v2/customers/{id}/payments. Use it for
// the first payment of a mandate (sequenceType first) and for recurring charges.
func (c *Client) CreateCustomerPayment(ctx context.Context, customerID string, body any) (*Payment, error) {
	return create[Payment](ctx, c, "v2/customers/"+seg(customerID)+"/payments", body)
}

// ListCustomerPayments lists the payments of a customer: GET /v2/customers/{id}/payments.
func (c *Client) ListCustomerPayments(ctx context.Context, customerID string, q Query) (*Page[Payment], error) {
	return list[Payment](ctx, c, "v2/customers/"+seg(customerID)+"/payments", q)
}

// CreateMandate creates a mandate: POST /v2/customers/{id}/mandates.
func (c *Client) CreateMandate(ctx context.Context, customerID string, body any) (*Mandate, error) {
	return create[Mandate](ctx, c, "v2/customers/"+seg(customerID)+"/mandates", body)
}

// GetMandate gets a mandate: GET /v2/customers/{customerId}/mandates/{id}.
func (c *Client) GetMandate(ctx context.Context, customerID, id string) (*Mandate, error) {
	return fetch[Mandate](ctx, c, "v2/customers/"+seg(customerID)+"/mandates/"+seg(id), Query{})
}

// ListMandates lists the mandates of a customer: GET /v2/customers/{id}/mandates.
func (c *Client) ListMandates(ctx context.Context, customerID string, q Query) (*Page[Mandate], error) {
	return list[Mandate](ctx, c, "v2/customers/"+seg(customerID)+"/mandates", q)
}

// RevokeMandate revokes a mandate: DELETE /v2/customers/{customerId}/mandates/{id}.
func (c *Client) RevokeMandate(ctx context.Context, customerID, id string) error {
	return remove(ctx, c, "v2/customers/"+seg(customerID)+"/mandates/"+seg(id))
}

// CreateSubscription creates a subscription: POST /v2/customers/{id}/subscriptions.
func (c *Client) CreateSubscription(ctx context.Context, customerID string, body any) (*Subscription, error) {
	return create[Subscription](ctx, c, "v2/customers/"+seg(customerID)+"/subscriptions", body)
}

// GetSubscription gets a subscription: GET /v2/customers/{customerId}/subscriptions/{id}.
func (c *Client) GetSubscription(ctx context.Context, customerID, id string) (*Subscription, error) {
	return fetch[Subscription](ctx, c, "v2/customers/"+seg(customerID)+"/subscriptions/"+seg(id), Query{})
}

// ListSubscriptions lists the subscriptions of a customer: GET /v2/customers/{id}/subscriptions.
func (c *Client) ListSubscriptions(ctx context.Context, customerID string, q Query) (*Page[Subscription], error) {
	return list[Subscription](ctx, c, "v2/customers/"+seg(customerID)+"/subscriptions", q)
}

// ListAllSubscriptions lists all subscriptions of the account: GET /v2/subscriptions.
func (c *Client) ListAllSubscriptions(ctx context.Context, q Query) (*Page[Subscription], error) {
	return list[Subscription](ctx, c, "v2/subscriptions", q)
}

// UpdateSubscription updates a subscription: PATCH /v2/customers/{customerId}/subscriptions/{id}.
func (c *Client) UpdateSubscription(ctx context.Context, customerID, id string, body any) (*Subscription, error) {
	return patch[Subscription](ctx, c, "v2/customers/"+seg(customerID)+"/subscriptions/"+seg(id), body)
}

// CancelSubscription cancels a subscription: DELETE /v2/customers/{customerId}/subscriptions/{id}.
func (c *Client) CancelSubscription(ctx context.Context, customerID, id string) (*Subscription, error) {
	return removeJSON[Subscription](ctx, c, "v2/customers/"+seg(customerID)+"/subscriptions/"+seg(id))
}

// ListSubscriptionPayments lists the payments of a subscription:
// GET /v2/customers/{customerId}/subscriptions/{id}/payments.
func (c *Client) ListSubscriptionPayments(ctx context.Context, customerID, id string, q Query) (*Page[Payment], error) {
	return list[Payment](ctx, c, "v2/customers/"+seg(customerID)+"/subscriptions/"+seg(id)+"/payments", q)
}
