package paypal

import (
	"context"
	"net/http"
	"strings"
)

// InvoiceMessage is the message of send, remind and cancel invoice calls.
type InvoiceMessage struct {
	Subject              string
	Note                 string
	SendToRecipient      bool
	SendToInvoicer       bool
	AdditionalRecipients []string
}

// NewInvoiceMessage returns a message that goes to the recipient and not to the invoicer.
func NewInvoiceMessage(subject, note string) InvoiceMessage {
	return InvoiceMessage{Subject: subject, Note: note, SendToRecipient: true}
}

// Payload returns the request body. Empty subject, note and recipients are left out.
func (m InvoiceMessage) Payload() Object {
	data := Object{"send_to_invoicer": m.SendToInvoicer, "send_to_recipient": m.SendToRecipient}
	setIfNotEmpty(data, "subject", m.Subject)
	setIfNotEmpty(data, "note", m.Note)
	if len(m.AdditionalRecipients) > 0 {
		data["additional_recipients"] = m.AdditionalRecipients
	}

	return data
}

// extractQRCode pulls the base64 image out of the multipart body PayPal answers with.
func extractQRCode(body string) string {
	const marker = "application/octet-stream"
	if i := strings.Index(strings.ToLower(body), marker); i >= 0 {
		rest := body[i+len(marker):]
		if end := strings.Index(rest, "--"); end >= 0 {
			rest = rest[:end]
		}
		if image := strings.Join(strings.Fields(rest), ""); image != "" {
			return image
		}
	}

	return strings.TrimSpace(body)
}

// CreateInvoice creates a draft invoice (POST /v2/invoicing/invoices).
func (c *Client) CreateInvoice(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v2/invoicing/invoices", body)
}

// ListInvoices lists invoices, paged by the handle. fields limits the answer.
func (c *Client) ListInvoices(ctx context.Context, fields ...string) (Object, error) {
	req := c.paged(newRequest(http.MethodGet, "v2/invoicing/invoices"), 0).qOpt("fields", strings.Join(fields, ","))

	return c.obj(ctx, req)
}

// SendInvoice sends a draft invoice.
func (c *Client) SendInvoice(ctx context.Context, invoiceID string, message InvoiceMessage) (Object, error) {
	return c.call(ctx, http.MethodPost, "v2/invoicing/invoices/"+seg(invoiceID)+"/send", message.Payload())
}

// SendInvoiceReminder sends a payment reminder.
func (c *Client) SendInvoiceReminder(ctx context.Context, invoiceID string, message InvoiceMessage) error {
	return c.callUnit(ctx, http.MethodPost, "v2/invoicing/invoices/"+seg(invoiceID)+"/remind", message.Payload())
}

// CancelInvoice cancels a sent invoice.
func (c *Client) CancelInvoice(ctx context.Context, invoiceID string, message InvoiceMessage) error {
	return c.callUnit(ctx, http.MethodPost, "v2/invoicing/invoices/"+seg(invoiceID)+"/cancel", message.Payload())
}

// RegisterPaymentInvoice records an external payment. paymentDate is YYYY-MM-DD; the amount is a decimal
// string formatted for the handle's currency.
func (c *Client) RegisterPaymentInvoice(ctx context.Context, invoiceID, paymentDate, method, amount, note, paymentID string) (Object, error) {
	money, err := c.money(amount)
	if err != nil {
		return nil, err
	}
	body := Object{"payment_id": paymentID, "payment_date": paymentDate, "method": method, "note": note, "amount": money}

	return c.call(ctx, http.MethodPost, "v2/invoicing/invoices/"+seg(invoiceID)+"/payments", body)
}

// DeleteExternalPaymentInvoice deletes an external payment record.
func (c *Client) DeleteExternalPaymentInvoice(ctx context.Context, invoiceID, transactionID string) error {
	return c.callUnit(ctx, http.MethodDelete, "v2/invoicing/invoices/"+seg(invoiceID)+"/payments/"+seg(transactionID), nil)
}

// RefundInvoice records an external refund. refundDate is YYYY-MM-DD.
func (c *Client) RefundInvoice(ctx context.Context, invoiceID, refundDate, method, amount string) (Object, error) {
	money, err := c.money(amount)
	if err != nil {
		return nil, err
	}
	body := Object{"refund_date": refundDate, "method": method, "amount": money}

	return c.call(ctx, http.MethodPost, "v2/invoicing/invoices/"+seg(invoiceID)+"/refunds", body)
}

// DeleteRefundInvoice deletes an external refund record.
func (c *Client) DeleteRefundInvoice(ctx context.Context, invoiceID, transactionID string) error {
	return c.callUnit(ctx, http.MethodDelete, "v2/invoicing/invoices/"+seg(invoiceID)+"/refunds/"+seg(transactionID), nil)
}

// GenerateQRCodeInvoice generates the QR code of an invoice and returns the base64 image. width and height
// are 150 to 500 pixels; action is "pay" or "details".
func (c *Client) GenerateQRCodeInvoice(ctx context.Context, invoiceID string, width, height int, action string) (string, error) {
	for _, dim := range []struct {
		name  string
		value int
	}{{"width", width}, {"height", height}} {
		if dim.value < 150 || dim.value > 500 {
			return "", invalidf("QR code %s must be between 150 and 500 pixels, %d given.", dim.name, dim.value)
		}
	}
	action = strings.ToLower(action)
	if action != "pay" && action != "details" {
		return "", invalidf("QR code action must be 'pay' or 'details', '%s' given.", action)
	}
	req, err := newRequest(http.MethodPost, "v2/invoicing/invoices/"+seg(invoiceID)+"/generate-qr-code").
		json(Object{"width": width, "height": height, "action": action})
	if err != nil {
		return "", err
	}
	resp, err := c.execute(ctx, req)
	if err != nil {
		return "", err
	}

	return extractQRCode(string(resp.body)), nil
}

// GenerateInvoiceNumber returns the next invoice number.
func (c *Client) GenerateInvoiceNumber(ctx context.Context) (Object, error) {
	return c.obj(ctx, newRequest(http.MethodPost, "v2/invoicing/generate-next-invoice-number").emptyObject())
}

// ShowInvoiceDetails shows an invoice.
func (c *Client) ShowInvoiceDetails(ctx context.Context, invoiceID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v2/invoicing/invoices/"+seg(invoiceID), nil)
}

// UpdateInvoice replaces an invoice (PUT). The notification flags are only sent as "false" when turned off.
func (c *Client) UpdateInvoice(ctx context.Context, invoiceID string, body any, sendToRecipient, sendToInvoicer bool) (Object, error) {
	req := newRequest(http.MethodPut, "v2/invoicing/invoices/"+seg(invoiceID))
	if !sendToRecipient {
		req.q("send_to_recipient", "false")
	}
	if !sendToInvoicer {
		req.q("send_to_invoicer", "false")
	}
	req, err := req.json(body)
	if err != nil {
		return nil, err
	}

	return c.obj(ctx, req)
}

// DeleteInvoice deletes a draft invoice.
func (c *Client) DeleteInvoice(ctx context.Context, invoiceID string) error {
	return c.callUnit(ctx, http.MethodDelete, "v2/invoicing/invoices/"+seg(invoiceID), nil)
}

// SearchInvoices searches invoices with the filters, paged by the handle.
func (c *Client) SearchInvoices(ctx context.Context, filters *InvoiceSearchFilters) (Object, error) {
	payload, err := filters.Payload()
	if err != nil {
		return nil, err
	}
	req, err := c.paged(newRequest(http.MethodPost, "v2/invoicing/search-invoices"), 0).json(payload)
	if err != nil {
		return nil, err
	}

	return c.obj(ctx, req)
}

// ListInvoiceTemplates lists invoice templates, paged by the handle. fields is "all" when empty.
func (c *Client) ListInvoiceTemplates(ctx context.Context, fields string) (Object, error) {
	if fields == "" {
		fields = "all"
	}
	req := newRequest(http.MethodGet, "v2/invoicing/templates").qInt("page", c.page).qInt("page_size", c.pageSize).q("fields", fields)

	return c.obj(ctx, req)
}

// CreateInvoiceTemplate creates an invoice template.
func (c *Client) CreateInvoiceTemplate(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v2/invoicing/templates", body)
}

// ShowInvoiceTemplateDetails shows an invoice template.
func (c *Client) ShowInvoiceTemplateDetails(ctx context.Context, templateID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v2/invoicing/templates/"+seg(templateID), nil)
}

// UpdateInvoiceTemplate replaces an invoice template (PUT).
func (c *Client) UpdateInvoiceTemplate(ctx context.Context, templateID string, body any) (Object, error) {
	return c.call(ctx, http.MethodPut, "v2/invoicing/templates/"+seg(templateID), body)
}

// DeleteInvoiceTemplate deletes an invoice template.
func (c *Client) DeleteInvoiceTemplate(ctx context.Context, templateID string) error {
	return c.callUnit(ctx, http.MethodDelete, "v2/invoicing/templates/"+seg(templateID), nil)
}
