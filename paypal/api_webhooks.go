package paypal

import (
	"context"
	"net/http"
)

// CreateWebhook creates a webhook for the URL that listens to the named event types, such as "PAYMENT.CAPTURE.COMPLETED".
func (c *Client) CreateWebhook(ctx context.Context, url string, events ...string) (Object, error) {
	types := make([]Object, len(events))
	for i, name := range events {
		types[i] = Object{"name": name}
	}

	return c.call(ctx, http.MethodPost, "v1/notifications/webhooks", Object{"url": url, "event_types": types})
}

// ListWebhooks lists the webhooks of the app.
func (c *Client) ListWebhooks(ctx context.Context) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/notifications/webhooks", nil)
}

// DeleteWebhook deletes a webhook.
func (c *Client) DeleteWebhook(ctx context.Context, webhookID string) error {
	return c.callUnit(ctx, http.MethodDelete, "v1/notifications/webhooks/"+seg(webhookID), nil)
}

// UpdateWebhook patches a webhook with a JSON Patch array.
func (c *Client) UpdateWebhook(ctx context.Context, webhookID string, patch any) (Object, error) {
	return c.call(ctx, http.MethodPatch, "v1/notifications/webhooks/"+seg(webhookID), patch)
}

// ShowWebhookDetails shows a webhook.
func (c *Client) ShowWebhookDetails(ctx context.Context, webhookID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/notifications/webhooks/"+seg(webhookID), nil)
}

// ListWebhookEvents lists the event types a webhook subscribes to.
func (c *Client) ListWebhookEvents(ctx context.Context, webhookID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/notifications/webhooks/"+seg(webhookID)+"/event-types", nil)
}

// ListEventTypes lists every event type PayPal can send.
func (c *Client) ListEventTypes(ctx context.Context) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/notifications/webhooks-event-types", nil)
}

// ListEvents lists sent webhook events, filtered by start_time, end_time, page_size, transaction_id or event_type.
func (c *Client) ListEvents(ctx context.Context, filters Query) (Object, error) {
	return c.obj(ctx, filters.apply(newRequest(http.MethodGet, "v1/notifications/webhooks-events")))
}

// ShowEventDetails shows a sent webhook event.
func (c *Client) ShowEventDetails(ctx context.Context, eventID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/notifications/webhooks-events/"+seg(eventID), nil)
}

// ResendEventNotification resends a webhook event to the given webhooks (all subscribed webhooks when none is given).
func (c *Client) ResendEventNotification(ctx context.Context, eventID string, webhookIDs ...string) (Object, error) {
	if webhookIDs == nil {
		webhookIDs = []string{}
	}

	return c.call(ctx, http.MethodPost, "v1/notifications/webhooks-events/"+seg(eventID)+"/resend", Object{"webhook_ids": webhookIDs})
}

// SimulateWebhookEvent simulates a webhook event. Either a webhook id or a URL is required;
// resourceVersion may be empty.
func (c *Client) SimulateWebhookEvent(ctx context.Context, eventType, webhookID, url, resourceVersion string) (Object, error) {
	if webhookID == "" && url == "" {
		return nil, invalidf("Either a webhook ID or a URL is required to simulate a webhook event.")
	}
	body := Object{"event_type": eventType}
	setIfNotEmpty(body, "webhook_id", webhookID)
	setIfNotEmpty(body, "url", url)
	setIfNotEmpty(body, "resource_version", resourceVersion)

	return c.call(ctx, http.MethodPost, "v1/notifications/simulate-event", body)
}
