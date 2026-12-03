package paypal_test

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/paypal"
)

func TestDisputesAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"list clamps the page size", func(c *paypal.Client) error {
			return discard(c.WithPageSize(500).ListDisputes(ctx(), paypal.Query{"dispute_state": "OPEN"}))
		}, "GET", "/v1/customer/disputes", "page_size=50&dispute_state=OPEN", ""},
		{"update", func(c *paypal.Client) error { return discard(c.UpdateDispute(ctx(), "D1", []paypal.Object{})) },
			"PATCH", "/v1/customer/disputes/D1", "", `[]`},
		{"show", func(c *paypal.Client) error { return discard(c.ShowDisputeDetails(ctx(), "D1")) },
			"GET", "/v1/customer/disputes/D1", "", ""},
		{"acknowledge return", func(c *paypal.Client) error {
			return discard(c.AcknowledgeItemReturned(ctx(), "D1", "got it", "ITEM_RECEIVED"))
		},
			"POST", "/v1/customer/disputes/D1/acknowledge-return-item", "", `{"note":"got it","acknowledgement_type":"ITEM_RECEIVED"}`},
		{"offer with amount", func(c *paypal.Client) error {
			return discard(c.MakeOfferToResolveDispute(ctx(), "D1", "n", "3", "REFUND", paypal.Object{"invoice_id": "I1"}))
		}, "POST", "/v1/customer/disputes/D1/make-offer", "", `{"note":"n","offer_type":"REFUND","invoice_id":"I1","offer_amount":{"currency_code":"USD","value":"3.00"}}`},
		{"offer without refund", func(c *paypal.Client) error {
			return discard(c.MakeOfferToResolveDispute(ctx(), "D1", "n", "", "REPLACEMENT_WITHOUT_REFUND", nil))
		}, "POST", "/v1/customer/disputes/D1/make-offer", "", `{"note":"n","offer_type":"REPLACEMENT_WITHOUT_REFUND"}`},
		{"escalate", func(c *paypal.Client) error { return discard(c.EscalateDisputeToClaim(ctx(), "D1", "n")) },
			"POST", "/v1/customer/disputes/D1/escalate", "", `{"note":"n"}`},
		{"accept offer", func(c *paypal.Client) error { return discard(c.AcceptDisputeOfferResolution(ctx(), "D1", "n")) },
			"POST", "/v1/customer/disputes/D1/accept-offer", "", `{"note":"n"}`},
		{"accept claim defaults to REFUND", func(c *paypal.Client) error { return discard(c.AcceptDisputeClaim(ctx(), "D1", "n", nil)) },
			"POST", "/v1/customer/disputes/D1/accept-claim", "", `{"note":"n","accept_claim_type":"REFUND"}`},
		{"accept claim keeps the given type", func(c *paypal.Client) error {
			return discard(c.AcceptDisputeClaim(ctx(), "D1", "n", paypal.Object{"accept_claim_type": "REFUND_WITH_RETURN"}))
		}, "POST", "/v1/customer/disputes/D1/accept-claim", "", `{"note":"n","accept_claim_type":"REFUND_WITH_RETURN"}`},
		{"require evidence seller", func(c *paypal.Client) error { return discard(c.UpdateDisputeStatus(ctx(), "D1", true)) },
			"POST", "/v1/customer/disputes/D1/require-evidence", "", `{"action":"SELLER_EVIDENCE"}`},
		{"require evidence buyer", func(c *paypal.Client) error { return discard(c.UpdateDisputeStatus(ctx(), "D1", false)) },
			"POST", "/v1/customer/disputes/D1/require-evidence", "", `{"action":"BUYER_EVIDENCE"}`},
		{"settle in the buyer's favor", func(c *paypal.Client) error { return discard(c.SettleDispute(ctx(), "D1", false)) },
			"POST", "/v1/customer/disputes/D1/adjudicate", "", `{"adjudication_outcome":"BUYER_FAVOR"}`},
		{"deny offer", func(c *paypal.Client) error { return discard(c.DeclineDisputeOfferResolution(ctx(), "D1", "n")) },
			"POST", "/v1/customer/disputes/D1/deny-offer", "", `{"note":"n"}`},
		{"message", func(c *paypal.Client) error { return discard(c.SendDisputeMessage(ctx(), "D1", "hi")) },
			"POST", "/v1/customer/disputes/D1/send-message", "", `{"message":"hi"}`},
	})
}

func multipartParts(t *testing.T, r rec) map[string][]string {
	t.Helper()
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		t.Fatalf("content type %q: %v", r.Header.Get("Content-Type"), err)
	}
	reader := multipart.NewReader(bytes.NewReader(r.Body), params["boundary"])
	out := map[string][]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(part)
		out[part.FormName()] = []string{part.FileName(), part.Header.Get("Content-Type"), string(data)}
	}

	return out
}

func TestDisputeEvidenceUploadsMultipart(t *testing.T) {
	f := newFake(t, nil)
	client := newClient(t, f)
	files := []paypal.EvidenceFile{
		{Name: "receipt.PDF", Data: []byte("%PDF-1")},
		{Name: "photo.jpeg", Data: []byte("jpg")},
	}
	evidences := []paypal.Object{{"evidence_type": "PROOF_OF_FULFILLMENT"}}

	if _, err := client.ProvideDisputeEvidence(ctx(), "D1", files, evidences); err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	equal(t, req.Path, "/v1/customer/disputes/D1/provide-evidence")
	parts := multipartParts(t, req)
	equal(t, parts["input"][1], "application/json")
	sameJSON(t, []byte(parts["input"][2]), `{"evidences":[{"evidence_type":"PROOF_OF_FULFILLMENT"}]}`)
	equal(t, parts["receipt.PDF"][0], "receipt.PDF")
	equal(t, parts["receipt.PDF"][1], "application/pdf")
	equal(t, parts["receipt.PDF"][2], "%PDF-1")
	equal(t, parts["photo.jpeg"][1], "image/jpeg")

	if _, err := client.AppealDispute(ctx(), "D1", files[:1], nil); err != nil {
		t.Fatal(err)
	}
	equal(t, f.last(t).Path, "/v1/customer/disputes/D1/appeal")
	if _, ok := multipartParts(t, f.last(t))["input"]; ok {
		t.Fatal("no evidences, no input part")
	}

	if _, err := client.ProvideDisputeSupportingInfo(ctx(), "D1", "my notes", nil); err != nil {
		t.Fatal(err)
	}
	equal(t, f.last(t).Path, "/v1/customer/disputes/D1/provide-supporting-info")
	sameJSON(t, []byte(multipartParts(t, f.last(t))["input"][2]), `{"notes":"my notes"}`)
}

func TestDisputeEvidenceIsValidatedBeforeAnyRequest(t *testing.T) {
	f := newFake(t, nil)
	client := newClient(t, f)
	for name, files := range map[string][]paypal.EvidenceFile{
		"wrong type":    {{Name: "notes.txt", Data: []byte("x")}},
		"no extension":  {{Name: "notes", Data: []byte("x")}},
		"file too big":  {{Name: "big.png", Data: make([]byte, paypal.MaxEvidenceFileBytes+1)}},
		"total too big": {{Name: "a.png", Data: make([]byte, 9<<20)}, {Name: "b.png", Data: make([]byte, 9<<20)}, {Name: "c.png", Data: make([]byte, 9<<20)}, {Name: "d.png", Data: make([]byte, 9<<20)}, {Name: "e.png", Data: make([]byte, 9<<20)}, {Name: "f.png", Data: make([]byte, 9<<20)}},
	} {
		_, err := client.ProvideDisputeEvidence(ctx(), "D1", files, nil)
		if !errors.Is(err, paypal.ErrInvalidArgument) || !strings.Contains(err.Error(), "Invalid evidence file type") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	equal(t, len(f.api()), 0)
	equal(t, paypal.EvidenceMimeType("a.PNG"), "image/png")
	equal(t, paypal.EvidenceMimeType("a.gif"), "image/gif")
	equal(t, paypal.EvidenceMimeType("a.txt"), "")
}

func TestEvidenceFromPaths(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/proof.png"
	if err := writeFile(path, "png-data"); err != nil {
		t.Fatal(err)
	}
	files, err := paypal.EvidenceFromPaths(path)
	if err != nil || len(files) != 1 || files[0].Name != "proof.png" || string(files[0].Data) != "png-data" {
		t.Fatalf("%v %v", files, err)
	}
	if _, err := paypal.EvidenceFromPaths(dir + "/missing.png"); !errors.Is(err, paypal.ErrInvalidArgument) {
		t.Fatal(err)
	}
}

func TestInvoicingAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"create", func(c *paypal.Client) error { return discard(c.CreateInvoice(ctx(), paypal.Object{"a": 1})) },
			"POST", "/v2/invoicing/invoices", "", `{"a":1}`},
		{"list", func(c *paypal.Client) error { return discard(c.ListInvoices(ctx(), "items", "amount")) },
			"GET", "/v2/invoicing/invoices", "page=1&page_size=20&total_required=true&fields=items%2Camount", ""},
		{"send", func(c *paypal.Client) error {
			return discard(c.SendInvoice(ctx(), "INV2-1", paypal.InvoiceMessage{Subject: "Hi", Note: "Pay", SendToRecipient: true, AdditionalRecipients: []string{"b@x.test"}}))
		}, "POST", "/v2/invoicing/invoices/INV2-1/send", "", `{"send_to_invoicer":false,"send_to_recipient":true,"subject":"Hi","note":"Pay","additional_recipients":["b@x.test"]}`},
		{"remind", func(c *paypal.Client) error {
			return c.SendInvoiceReminder(ctx(), "INV2-1", paypal.NewInvoiceMessage("", ""))
		},
			"POST", "/v2/invoicing/invoices/INV2-1/remind", "", `{"send_to_invoicer":false,"send_to_recipient":true}`},
		{"cancel", func(c *paypal.Client) error {
			return c.CancelInvoice(ctx(), "INV2-1", paypal.NewInvoiceMessage("Cancelled", ""))
		},
			"POST", "/v2/invoicing/invoices/INV2-1/cancel", "", `{"send_to_invoicer":false,"send_to_recipient":true,"subject":"Cancelled"}`},
		{"register payment", func(c *paypal.Client) error {
			return discard(c.RegisterPaymentInvoice(ctx(), "INV2-1", "2026-01-05", "BANK_TRANSFER", "100", "paid", "PAY-1"))
		}, "POST", "/v2/invoicing/invoices/INV2-1/payments", "",
			`{"payment_id":"PAY-1","payment_date":"2026-01-05","method":"BANK_TRANSFER","note":"paid","amount":{"currency_code":"USD","value":"100.00"}}`},
		{"delete payment", func(c *paypal.Client) error { return c.DeleteExternalPaymentInvoice(ctx(), "INV2-1", "TX1") },
			"DELETE", "/v2/invoicing/invoices/INV2-1/payments/TX1", "", ""},
		{"refund", func(c *paypal.Client) error {
			return discard(c.RefundInvoice(ctx(), "INV2-1", "2026-01-06", "CASH", "10.5"))
		},
			"POST", "/v2/invoicing/invoices/INV2-1/refunds", "", `{"refund_date":"2026-01-06","method":"CASH","amount":{"currency_code":"USD","value":"10.50"}}`},
		{"delete refund", func(c *paypal.Client) error { return c.DeleteRefundInvoice(ctx(), "INV2-1", "TX2") },
			"DELETE", "/v2/invoicing/invoices/INV2-1/refunds/TX2", "", ""},
		{"next number", func(c *paypal.Client) error { return discard(c.GenerateInvoiceNumber(ctx())) },
			"POST", "/v2/invoicing/generate-next-invoice-number", "", `{}`},
		{"show", func(c *paypal.Client) error { return discard(c.ShowInvoiceDetails(ctx(), "INV2-1")) },
			"GET", "/v2/invoicing/invoices/INV2-1", "", ""},
		{"update", func(c *paypal.Client) error {
			return discard(c.UpdateInvoice(ctx(), "INV2-1", paypal.Object{"a": 1}, true, true))
		},
			"PUT", "/v2/invoicing/invoices/INV2-1", "", `{"a":1}`},
		{"update without notifications", func(c *paypal.Client) error {
			return discard(c.UpdateInvoice(ctx(), "INV2-1", paypal.Object{"a": 1}, false, false))
		},
			"PUT", "/v2/invoicing/invoices/INV2-1", "send_to_recipient=false&send_to_invoicer=false", `{"a":1}`},
		{"delete", func(c *paypal.Client) error { return c.DeleteInvoice(ctx(), "INV2-1") },
			"DELETE", "/v2/invoicing/invoices/INV2-1", "", ""},
		{"search", func(c *paypal.Client) error {
			return discard(c.WithPage(2).SearchInvoices(ctx(), paypal.NewInvoiceSearchFilters().RecipientEmail("b@x.test").Status("PAID", "SENT")))
		}, "POST", "/v2/invoicing/search-invoices", "page=2&page_size=20&total_required=true", `{"recipient_email":"b@x.test","status":["PAID","SENT"]}`},
		{"templates", func(c *paypal.Client) error { return discard(c.ListInvoiceTemplates(ctx(), "")) },
			"GET", "/v2/invoicing/templates", "page=1&page_size=20&fields=all", ""},
		{"create template", func(c *paypal.Client) error { return discard(c.CreateInvoiceTemplate(ctx(), paypal.Object{"a": 1})) },
			"POST", "/v2/invoicing/templates", "", `{"a":1}`},
		{"show template", func(c *paypal.Client) error { return discard(c.ShowInvoiceTemplateDetails(ctx(), "TEMP-1")) },
			"GET", "/v2/invoicing/templates/TEMP-1", "", ""},
		{"update template", func(c *paypal.Client) error {
			return discard(c.UpdateInvoiceTemplate(ctx(), "TEMP-1", paypal.Object{"a": 1}))
		},
			"PUT", "/v2/invoicing/templates/TEMP-1", "", `{"a":1}`},
		{"delete template", func(c *paypal.Client) error { return c.DeleteInvoiceTemplate(ctx(), "TEMP-1") },
			"DELETE", "/v2/invoicing/templates/TEMP-1", "", ""},
	})
}

func TestInvoiceQRCode(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) {
		return 200, "--b\r\nContent-Type: application/octet-stream\r\n\r\niVBORw0K\r\nGgo=\r\n--b--"
	})
	client := newClient(t, f)
	code, err := client.GenerateQRCodeInvoice(ctx(), "INV2-1", 300, 300, "PAY")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, code, "iVBORw0KGgo=")
	sameJSON(t, f.last(t).Body, `{"width":300,"height":300,"action":"pay"}`)
	equal(t, f.last(t).Path, "/v2/invoicing/invoices/INV2-1/generate-qr-code")

	before := len(f.api())
	for _, bad := range []struct {
		w, h   int
		action string
	}{{149, 300, "pay"}, {300, 501, "pay"}, {300, 300, "buy"}} {
		if _, err := client.GenerateQRCodeInvoice(ctx(), "INV2-1", bad.w, bad.h, bad.action); !errors.Is(err, paypal.ErrInvalidArgument) {
			t.Fatalf("%v: %v", bad, err)
		}
	}
	equal(t, len(f.api()), before)

	plain := newFake(t, func(int, rec) (int, string) { return 200, "plainbase64" })
	code, _ = newClient(t, plain).GenerateQRCodeInvoice(ctx(), "I", 150, 500, "details")
	equal(t, code, "plainbase64")
}

func TestInvoiceSearchFilters(t *testing.T) {
	archived := true
	payload, err := paypal.NewInvoiceSearchFilters().
		RecipientFirstName("Ada").RecipientLastName("L").RecipientBusinessName("Acme").InvoiceNumber("0001").
		ReferenceOrMemo("ref", false).ReferenceOrMemo("note", true).CurrencyCode("eur").
		AmountRange("1", "10.5", "usd").
		DateRange("2026-01-01", "2026-01-31", "invoice_date").
		DateRange("2026-01-01", "2026-01-02", "payment_date").
		DateRange("2026-02-01T10:30:00Z", "2026-02-03", "creation_date").
		Archived(&archived).Fields("amount").Payload()
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, []byte(mustJSON(t, payload)), `{
		"recipient_first_name":"Ada","recipient_last_name":"L","recipient_business_name":"Acme","invoice_number":"0001",
		"reference":"ref","memo":"note","currency_code":"EUR",
		"total_amount_range":{"lower_amount":{"currency_code":"USD","value":"1.00"},"upper_amount":{"currency_code":"USD","value":"10.50"}},
		"invoice_date_range":{"start":"2026-01-01","end":"2026-01-31"},
		"payment_date_range":{"start":"2026-01-01T00:00:00Z","end":"2026-01-02T23:59:59Z"},
		"creation_date_range":{"start":"2026-02-01T10:30:00Z","end":"2026-02-03T23:59:59Z"},
		"archived":true,"fields":["amount"]}`)

	nilArchived, _ := paypal.NewInvoiceSearchFilters().Archived(nil).Payload()
	if v, ok := nilArchived["archived"]; !ok || v != (*bool)(nil) {
		t.Fatalf("%v", nilArchived)
	}

	for name, f := range map[string]*paypal.InvoiceSearchFilters{
		"status":       paypal.NewInvoiceSearchFilters().Status("NOPE"),
		"amount order": paypal.NewInvoiceSearchFilters().AmountRange("10", "1", "USD"),
		"amount parse": paypal.NewInvoiceSearchFilters().AmountRange("x", "1", "USD"),
		"date order":   paypal.NewInvoiceSearchFilters().DateRange("2026-02-01", "2026-01-01", "due_date"),
		"datetime":     paypal.NewInvoiceSearchFilters().DateRange("2026-02-01", "2026-01-01", "payment_date"),
		"date type":    paypal.NewInvoiceSearchFilters().DateRange("2026-01-01", "2026-01-02", "ship_date"),
		"date parse":   paypal.NewInvoiceSearchFilters().DateRange("yesterday", "2026-01-02", "due_date"),
	} {
		if _, err := f.Payload(); !errors.Is(err, paypal.ErrInvalidArgument) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// The first error wins and a later valid call does not clear it.
	f := paypal.NewInvoiceSearchFilters().Status("NOPE").RecipientEmail("a@b.test")
	if _, err := f.Payload(); err == nil || !strings.Contains(err.Error(), "status should be always one of these") {
		t.Fatal(err)
	}
	// An invalid search sends nothing.
	fake := newFake(t, nil)
	if _, err := newClient(t, fake).SearchInvoices(ctx(), f); err == nil {
		t.Fatal("want an error")
	}
	equal(t, len(fake.api()), 0)
}
