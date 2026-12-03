# Changelog

## v0.1.0

Initial release: a Go port of `srmklive/paypal`.

- Client with OAuth token cache and refresh, retry policy with idempotency keys, per-call handles
  (`WithCurrency`, `WithPage`, `WithHeader`, `WithIdempotencyKey`, `WithPartnerAttributionID`), `Request` and `SendRaw`.
- All 25 REST API groups: orders, payments, subscriptions, billing plans, catalog products, billing agreements, invoicing,
  webhooks management, payouts, referenced payouts, disputes, tracking, partner referrals, identity, reporting,
  vault tokens, web experience profiles and eligible payment methods.
- Amounts as decimal strings with exact arithmetic (`Money`, `FormatAmount`, `FormatMinor`, `FormatPercentage`).
- Builders: `BillingPlanBuilder`, `SubscriptionBuilder`, `PlanPricingUpdate`, `InvoiceSearchFilters`, `PaymentSource`,
  `ExperienceContext`, `StoredCredential`.
- Webhook verification through the API and locally (CRC32 and RSA), `WebhookEvent`, `WebhookHandler`; classic IPN verification.
- `paypaltest.Mock`, the counterpart of the PHP `MockPayPalClient`.
