package paypal

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ----------------------------------------------------------------------------------------------------
// Shipment tracking v1
// https://developer.paypal.com/docs/api/tracking/v1/
// ----------------------------------------------------------------------------------------------------

// AddBatchTracking adds tracking information for several transactions.
func (c *Client) AddBatchTracking(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/shipping/trackers-batch", body)
}

// AddTracking adds tracking information for a transaction.
func (c *Client) AddTracking(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/shipping/trackers", body)
}

// ListTrackingDetails lists the tracking information of a transaction; trackingNumber may be empty.
func (c *Client) ListTrackingDetails(ctx context.Context, transactionID, trackingNumber string) (Object, error) {
	req := newRequest(http.MethodGet, "v1/shipping/trackers").q("transaction_id", transactionID).qOpt("tracking_number", trackingNumber)

	return c.obj(ctx, req)
}

// UpdateTrackingDetails replaces the tracking information (PUT /v1/shipping/trackers/{id}).
func (c *Client) UpdateTrackingDetails(ctx context.Context, trackingID string, body any) error {
	return c.callUnit(ctx, http.MethodPut, "v1/shipping/trackers/"+seg(trackingID), body)
}

// ShowTrackingDetails shows the tracking information of a tracker.
func (c *Client) ShowTrackingDetails(ctx context.Context, trackingID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/shipping/trackers/"+seg(trackingID), nil)
}

// ----------------------------------------------------------------------------------------------------
// Payouts and referenced payouts
// https://developer.paypal.com/docs/api/payments.payouts-batch/v1/
// https://developer.paypal.com/docs/api/referenced-payouts/v1/
// ----------------------------------------------------------------------------------------------------

// CreateBatchPayout creates a batch payout. Use WithIdempotencyKey (PayPal-Request-Id) to make it safe to retry.
func (c *Client) CreateBatchPayout(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/payments/payouts", body)
}

// ShowBatchPayoutDetails shows a payout batch. A zero page or pageSize is not sent.
func (c *Client) ShowBatchPayoutDetails(ctx context.Context, payoutBatchID string, page, pageSize int, totalRequired bool) (Object, error) {
	req := newRequest(http.MethodGet, "v1/payments/payouts/"+seg(payoutBatchID))
	if page > 0 {
		req.qInt("page", page)
	}
	if pageSize > 0 {
		req.qInt("page_size", pageSize)
	}
	if totalRequired {
		req.qBool("total_required", true)
	}

	return c.obj(ctx, req)
}

// ShowPayoutItemDetails shows a payout item.
func (c *Client) ShowPayoutItemDetails(ctx context.Context, payoutItemID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/payments/payouts-item/"+seg(payoutItemID), nil)
}

// CancelUnclaimedPayoutItem cancels an unclaimed payout item.
func (c *Client) CancelUnclaimedPayoutItem(ctx context.Context, payoutItemID string) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/payments/payouts-item/"+seg(payoutItemID)+"/cancel", nil)
}

// CreateReferencedBatchPayout creates a referenced batch payout.
func (c *Client) CreateReferencedBatchPayout(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/payments/referenced-payouts", body)
}

// ListItemsReferencedInBatchPayout lists the items of a referenced batch payout.
func (c *Client) ListItemsReferencedInBatchPayout(ctx context.Context, batchPayoutID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/payments/referenced-payouts/"+seg(batchPayoutID), nil)
}

// CreateReferencedBatchPayoutItem creates a referenced payout item.
func (c *Client) CreateReferencedBatchPayoutItem(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/payments/referenced-payouts-items", body)
}

// ShowReferencedPayoutItemDetails shows a referenced payout item.
func (c *Client) ShowReferencedPayoutItemDetails(ctx context.Context, payoutItemID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/payments/referenced-payouts-items/"+seg(payoutItemID), nil)
}

// ----------------------------------------------------------------------------------------------------
// Reporting: transaction search and balances
// https://developer.paypal.com/docs/api/transaction-search/v1/
// ----------------------------------------------------------------------------------------------------

// ListTransactions searches transactions with the given filters (start_date, end_date, transaction_id ...).
// fields is "all" when empty. Paging comes from the handle.
func (c *Client) ListTransactions(ctx context.Context, filters Query, fields string) (Object, error) {
	if fields == "" {
		fields = "all"
	}
	req := filters.apply(newRequest(http.MethodGet, "v1/reporting/transactions")).
		q("fields", fields).qInt("page", c.page).qInt("page_size", c.pageSize)

	return c.obj(ctx, req)
}

// GetTransactionDetails returns one transaction of the last daysBack days (1 to 31), or nil when there is none.
func (c *Client) GetTransactionDetails(ctx context.Context, transactionID string, daysBack int) (Object, error) {
	daysBack = min(max(daysBack, 1), 31)
	now := time.Now()
	response, err := c.ListTransactions(ctx, Query{
		"transaction_id": transactionID,
		"start_date":     zulu(now.Add(-time.Duration(daysBack) * 24 * time.Hour)),
		"end_date":       zulu(now),
	}, "all")
	if err != nil {
		return nil, err
	}
	details, _ := response["transaction_details"].([]any)
	if len(details) == 0 {
		return nil, nil
	}
	first, _ := details[0].(map[string]any)

	return first, nil
}

// ListTransactionsForDateRange lists the transactions between two times. fields is "all" when empty.
func (c *Client) ListTransactionsForDateRange(ctx context.Context, start, end time.Time, fields string) (Object, error) {
	return c.ListTransactions(ctx, Query{"start_date": zulu(start), "end_date": zulu(end)}, fields)
}

// ListTransactionsByType lists the transactions of a transaction_type (such as "T0006") between two times.
func (c *Client) ListTransactionsByType(ctx context.Context, transactionType string, start, end time.Time) (Object, error) {
	return c.ListTransactions(ctx, Query{"transaction_type": transactionType, "start_date": zulu(start), "end_date": zulu(end)}, "all")
}

// ListTransactionsByStatus lists the transactions with a transaction_status (D, P, S or V) between two times.
func (c *Client) ListTransactionsByStatus(ctx context.Context, status string, start, end time.Time) (Object, error) {
	return c.ListTransactions(ctx, Query{"transaction_status": status, "start_date": zulu(start), "end_date": zulu(end)}, "all")
}

// ListBalances lists the balances as of a time (zero: now) in a currency (empty: the handle's currency).
func (c *Client) ListBalances(ctx context.Context, asOf time.Time, currency string) (Object, error) {
	if currency == "" {
		currency = c.currency
	}
	if asOf.IsZero() {
		asOf = time.Now()
	}
	req := newRequest(http.MethodGet, "v1/reporting/balances").q("currency_code", currency).q("as_of_time", zulu(asOf))

	return c.obj(ctx, req)
}

// ----------------------------------------------------------------------------------------------------
// Partner referrals and identity
// https://developer.paypal.com/docs/api/partner-referrals/v2/
// https://developer.paypal.com/docs/api/identity/v1/
// ----------------------------------------------------------------------------------------------------

const scimJSON = "application/scim+json"

// CreatePartnerReferral creates a partner referral (onboards a seller).
func (c *Client) CreatePartnerReferral(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v2/customer/partner-referrals", body)
}

// ShowReferralData shows the data of a partner referral.
func (c *Client) ShowReferralData(ctx context.Context, partnerReferralID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v2/customer/partner-referrals/"+seg(partnerReferralID), nil)
}

// ListSellerTrackingInformation lists the seller integration of a tracking id.
func (c *Client) ListSellerTrackingInformation(ctx context.Context, partnerID, trackingID string) (Object, error) {
	req := newRequest(http.MethodGet, "v1/customer/partners/"+seg(partnerID)+"/merchant-integrations").q("tracking_id", trackingID)

	return c.obj(ctx, req)
}

// ShowSellerStatus shows the onboarding status of a seller.
func (c *Client) ShowSellerStatus(ctx context.Context, partnerID, merchantID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/customer/partners/"+seg(partnerID)+"/merchant-integrations/"+seg(merchantID), nil)
}

// ListMerchantCredentials lists the credentials of the partner's merchants.
func (c *Client) ListMerchantCredentials(ctx context.Context, partnerID string) (Object, error) {
	return c.call(ctx, http.MethodGet, "v1/customer/partners/"+seg(partnerID)+"/merchant-integrations/credentials", nil)
}

// ShowProfileInfo shows the userinfo of the authenticated user (OpenID Connect).
func (c *Client) ShowProfileInfo(ctx context.Context) (Object, error) {
	req := newRequest(http.MethodGet, "v1/identity/openidconnect/userinfo").q("schema", "openid").
		header("Content-Type", "application/x-www-form-urlencoded")

	return c.obj(ctx, req)
}

// ListUsers lists SCIM users. filter may be empty; a zero startIndex or count is not sent.
func (c *Client) ListUsers(ctx context.Context, filter string, startIndex, count int) (Object, error) {
	req := newRequest(http.MethodGet, "v2/scim/Users").qOpt("filter", filter).header("Content-Type", scimJSON)
	if startIndex > 0 {
		req.q("startIndex", strconv.Itoa(startIndex))
	}
	if count > 0 {
		req.q("count", strconv.Itoa(count))
	}

	return c.obj(ctx, req)
}

// ShowUserDetails shows a SCIM user.
func (c *Client) ShowUserDetails(ctx context.Context, userID string) (Object, error) {
	return c.obj(ctx, newRequest(http.MethodGet, "v2/scim/Users/"+seg(userID)).header("Content-Type", scimJSON))
}

// DeleteUser deletes a SCIM user.
func (c *Client) DeleteUser(ctx context.Context, userID string) error {
	return c.unit(ctx, newRequest(http.MethodDelete, "v2/scim/Users/"+seg(userID)).header("Content-Type", scimJSON))
}

// MerchantApplication describes the application CreateMerchantApplication registers.
type MerchantApplication struct {
	ClientName      string
	RedirectURIs    []string
	Contacts        []string
	PayerID         string
	MigratedApp     string
	ApplicationType string // default "web"
	LogoURI         string
}

// CreateMerchantApplication registers a merchant application. Empty fields are omitted.
func (c *Client) CreateMerchantApplication(ctx context.Context, application MerchantApplication) (Object, error) {
	applicationType := application.ApplicationType
	if applicationType == "" {
		applicationType = "web"
	}
	body := Object{"application_type": applicationType}
	if len(application.RedirectURIs) > 0 {
		body["redirect_uris"] = application.RedirectURIs
	}
	setIfNotEmpty(body, "client_name", application.ClientName)
	setIfNotEmpty(body, "payer_id", application.PayerID)
	setIfNotEmpty(body, "migrated_app", application.MigratedApp)
	setIfNotEmpty(body, "logo_uri", application.LogoURI)
	if len(application.Contacts) > 0 {
		body["contacts"] = application.Contacts
	}

	return c.call(ctx, http.MethodPost, "v1/identity/applications", body)
}

// SetAccountProperties sets account features. accountProperty defaults to BRAINTREE_MERCHANT.
func (c *Client) SetAccountProperties(ctx context.Context, features []Object, accountProperty string) (Object, error) {
	if accountProperty == "" {
		accountProperty = "BRAINTREE_MERCHANT"
	}

	return c.call(ctx, http.MethodPost, "v1/identity/account-settings", Object{"account_property": accountProperty, "features": features})
}

// DisableAccountProperties disables an account property. accountProperty defaults to BRAINTREE_MERCHANT.
func (c *Client) DisableAccountProperties(ctx context.Context, accountProperty string) (Object, error) {
	if accountProperty == "" {
		accountProperty = "BRAINTREE_MERCHANT"
	}

	return c.call(ctx, http.MethodPost, "v1/identity/account-settings/deactivate", Object{"account_property": accountProperty})
}

// GetClientToken generates a client token for the JavaScript SDK (POST /v1/identity/generate-token).
func (c *Client) GetClientToken(ctx context.Context) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/identity/generate-token", nil)
}

// GenerateClientToken is an alias of GetClientToken (the PHP generateClientToken()).
func (c *Client) GenerateClientToken(ctx context.Context) (Object, error) {
	return c.GetClientToken(ctx)
}

// GenerateFastlaneClientToken generates a client token for Fastlane, for the given domains (none: any).
func (c *Client) GenerateFastlaneClientToken(ctx context.Context, domains ...string) (Object, error) {
	form := []kv{{"grant_type", "client_credentials"}, {"response_type", "client_token"}}
	if len(domains) > 0 {
		form = append(form, kv{"domains[]", strings.Join(domains, ",")})
	}
	var out Object
	err := c.oauth(ctx, form, &out)

	return out, err
}
