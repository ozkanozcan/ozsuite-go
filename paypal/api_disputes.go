package paypal

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
)

// Evidence upload limits of PayPal.
const (
	// MaxEvidenceFileBytes is the largest single evidence file (10 MB).
	MaxEvidenceFileBytes = 10 * 1024 * 1024
	// MaxEvidenceTotalBytes is the most a request may upload (50 MB).
	MaxEvidenceTotalBytes = 50 * 1024 * 1024
)

const invalidEvidence = "Invalid evidence file type provided. 1. The party can upload up to 50 MB of files per request. 2. Individual files must be smaller than 10 MB. 3. The supported file formats are JPG, JPEG, GIF, PNG, and PDF."

// EvidenceMimeType returns the MIME type PayPal accepts for an evidence file name (pdf, gif, jpg, jpeg, png), or "".
func EvidenceMimeType(fileName string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(fileName), ".")) {
	case "pdf":
		return "application/pdf"
	case "gif":
		return "image/gif"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	}

	return ""
}

// EvidenceFile is a file uploaded as dispute evidence.
type EvidenceFile struct {
	// Name is the file name; its extension decides the MIME type.
	Name string
	// Data is the content.
	Data []byte
}

// EvidenceFromPaths reads evidence files from disk.
func EvidenceFromPaths(paths ...string) ([]EvidenceFile, error) {
	files := make([]EvidenceFile, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, invalidf("Cannot read evidence file %s: %v", filepath.Base(path), err)
		}
		files = append(files, EvidenceFile{Name: filepath.Base(path), Data: data})
	}

	return files, nil
}

func (c *Client) disputeDocuments(ctx context.Context, disputeID, action string, files []EvidenceFile, input Object) (Object, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if input != nil {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", `form-data; name="input"`)
		header.Set("Content-Type", "application/json")
		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, invalidf("%v", err)
		}
		encoded, err := marshalJSON(input)
		if err != nil {
			return nil, err
		}
		_, _ = part.Write(encoded)
	}
	var total int64
	for _, file := range files {
		mime := EvidenceMimeType(file.Name)
		size := int64(len(file.Data))
		total += size
		if mime == "" || size > MaxEvidenceFileBytes || total > MaxEvidenceTotalBytes {
			return nil, invalidf("%s", invalidEvidence)
		}
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", `form-data; name="`+escapeQuotes(file.Name)+`"; filename="`+escapeQuotes(file.Name)+`"`)
		header.Set("Content-Type", mime)
		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, invalidf("%v", err)
		}
		_, _ = part.Write(file.Data)
	}
	if err := writer.Close(); err != nil {
		return nil, invalidf("%v", err)
	}
	req := newRequest(http.MethodPost, "v1/customer/disputes/"+seg(disputeID)+"/"+action)
	req.body, req.contentType = buf.Bytes(), writer.FormDataContentType()

	return c.obj(ctx, req)
}

func escapeQuotes(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "").Replace(s)
}

func (c *Client) disputeAction(ctx context.Context, disputeID, action string, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/customer/disputes/"+seg(disputeID)+"/"+action, body)
}

// ListDisputes lists disputes, filtered by Query (such as "disputed_transaction_id" or "dispute_state").
// The handle's page size (1 to 50) is sent as page_size.
func (c *Client) ListDisputes(ctx context.Context, filters Query) (Object, error) {
	req := newRequest(http.MethodGet, "v1/customer/disputes").qInt("page_size", min(max(c.pageSize, 1), 50))

	return c.obj(ctx, filters.apply(req))
}

// UpdateDispute patches a dispute with a JSON Patch array.
func (c *Client) UpdateDispute(ctx context.Context, disputeID string, patch any) (Object, error) {
	return c.call(ctx, http.MethodPatch, "v1/customer/disputes/"+seg(disputeID), patch)
}

// ShowDisputeDetails shows a dispute.
func (c *Client) ShowDisputeDetails(ctx context.Context, disputeID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/customer/disputes/"+seg(disputeID), nil)
}

// AcknowledgeItemReturned acknowledges that the returned item was received.
func (c *Client) AcknowledgeItemReturned(ctx context.Context, disputeID, note, acknowledgementType string) (Object, error) {
	return c.disputeAction(ctx, disputeID, "acknowledge-return-item", Object{"note": note, "acknowledgement_type": acknowledgementType})
}

func evidenceInput(evidences []Object) Object {
	if len(evidences) == 0 {
		return nil
	}

	return Object{"evidences": evidences}
}

// ProvideDisputeEvidence uploads evidence files (JPG, GIF, PNG, PDF, up to 10 MB each and 50 MB in all)
// and optional evidence descriptions.
func (c *Client) ProvideDisputeEvidence(ctx context.Context, disputeID string, files []EvidenceFile, evidences []Object) (Object, error) {
	return c.disputeDocuments(ctx, disputeID, "provide-evidence", files, evidenceInput(evidences))
}

// AppealDispute appeals a dispute with evidence files.
func (c *Client) AppealDispute(ctx context.Context, disputeID string, files []EvidenceFile, evidences []Object) (Object, error) {
	return c.disputeDocuments(ctx, disputeID, "appeal", files, evidenceInput(evidences))
}

// ProvideDisputeSupportingInfo provides notes and files for a dispute.
func (c *Client) ProvideDisputeSupportingInfo(ctx context.Context, disputeID, notes string, files []EvidenceFile) (Object, error) {
	return c.disputeDocuments(ctx, disputeID, "provide-supporting-info", files, Object{"notes": notes})
}

// MakeOfferToResolveDispute makes an offer. The amount is a decimal string formatted for the handle's
// currency and is not sent for the REPLACEMENT_WITHOUT_REFUND offer type. extra adds more fields (such as invoice_id).
func (c *Client) MakeOfferToResolveDispute(ctx context.Context, disputeID, note, amount, offerType string, extra Object) (Object, error) {
	body := copyObject(extra)
	body["note"] = note
	body["offer_type"] = offerType
	if offerType != "REPLACEMENT_WITHOUT_REFUND" {
		money, err := c.money(amount)
		if err != nil {
			return nil, err
		}
		body["offer_amount"] = money
	}

	return c.disputeAction(ctx, disputeID, "make-offer", body)
}

// EscalateDisputeToClaim escalates a dispute to a claim.
func (c *Client) EscalateDisputeToClaim(ctx context.Context, disputeID, note string) (Object, error) {
	return c.disputeAction(ctx, disputeID, "escalate", Object{"note": note})
}

// AcceptDisputeOfferResolution accepts the offer of the other party.
func (c *Client) AcceptDisputeOfferResolution(ctx context.Context, disputeID, note string) (Object, error) {
	return c.disputeAction(ctx, disputeID, "accept-offer", Object{"note": note})
}

// AcceptDisputeClaim accepts a claim. accept_claim_type defaults to REFUND.
func (c *Client) AcceptDisputeClaim(ctx context.Context, disputeID, note string, extra Object) (Object, error) {
	body := copyObject(extra)
	body["note"] = note
	if _, set := body["accept_claim_type"]; !set {
		body["accept_claim_type"] = "REFUND"
	}

	return c.disputeAction(ctx, disputeID, "accept-claim", body)
}

// UpdateDisputeStatus asks the seller (merchant true) or the buyer for evidence (sandbox only).
func (c *Client) UpdateDisputeStatus(ctx context.Context, disputeID string, merchant bool) (Object, error) {
	action := "BUYER_EVIDENCE"
	if merchant {
		action = "SELLER_EVIDENCE"
	}

	return c.disputeAction(ctx, disputeID, "require-evidence", Object{"action": action})
}

// SettleDispute settles a dispute in the seller's (merchant true) or the buyer's favor (sandbox only).
func (c *Client) SettleDispute(ctx context.Context, disputeID string, merchant bool) (Object, error) {
	outcome := "BUYER_FAVOR"
	if merchant {
		outcome = "SELLER_FAVOR"
	}

	return c.disputeAction(ctx, disputeID, "adjudicate", Object{"adjudication_outcome": outcome})
}

// DeclineDisputeOfferResolution declines the offer of the other party.
func (c *Client) DeclineDisputeOfferResolution(ctx context.Context, disputeID, note string) (Object, error) {
	return c.disputeAction(ctx, disputeID, "deny-offer", Object{"note": note})
}

// SendDisputeMessage sends a message to the other party.
func (c *Client) SendDisputeMessage(ctx context.Context, disputeID, message string) (Object, error) {
	return c.disputeAction(ctx, disputeID, "send-message", Object{"message": message})
}
