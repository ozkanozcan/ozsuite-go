package whatsapp

import (
	"bytes"
	"context"
	"net/http"

	core "github.com/ozkanozcan/ozsuite-go/whatsapp"
	laravel "go.laravel.com"
	"go.laravel.com/web"
)

// WebhookVerify returns the handler of Meta's verification handshake, the GET
// request Meta sends when you save the webhook URL. It answers with the
// challenge (200), 403 for a wrong token and 400 for a malformed request,
// using WHATSAPP_VERIFY_TOKEN. An empty token answers 500, never success.
//
// Register it yourself, on a route without CSRF protection such as routes/api.go:
//
//	route.Get("/whatsapp/webhook", whatsapp.WebhookVerify())
func WebhookVerify(opts ...WebhookOption) func(r *web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		return serve(webhookConfig(r), nil, opts, r)
	}
}

// WebhookReceive returns the handler of notifications, the POST request Meta
// sends for inbound messages and delivery statuses. It reads the raw body,
// verifies X-Hub-Signature-256 with WHATSAPP_APP_SECRET (401), parses the body
// (400) and calls fn. When fn returns an error the response is 500 so that
// Meta retries; otherwise it is 200. fn may be nil to only acknowledge.
//
// Register it yourself, on a route without CSRF protection such as routes/api.go:
//
//	route.Post("/whatsapp/webhook", whatsapp.WebhookReceive(handleWhatsApp))
//
// The callback runs before the response is sent, so keep it short: queue slow
// work with the request's Background or a job.
func WebhookReceive(fn func(ctx context.Context, w Webhook) error, opts ...WebhookOption) func(r *web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		return serve(webhookConfig(r), fn, opts, r)
	}
}

// webhookConfig reads the secrets of the package that r's application installed.
func webhookConfig(r *web.Request) core.WebhookConfig {
	if cfg := laravel.ServicesOf[*Package](r).webhook.Load(); cfg != nil {
		return *cfg
	}

	return core.WebhookConfig{}
}

// serve runs the core handler, so both transports share one set of rules, and
// turns its answer into a web.Response.
func serve(cfg core.WebhookConfig, fn func(ctx context.Context, w Webhook) error, opts []WebhookOption, r *web.Request) *web.Response {
	rec := &recorder{header: http.Header{}, status: http.StatusOK}
	core.NewWebhookHandler(cfg, fn, opts...).ServeHTTP(rec, r.Request)

	res := web.Text(rec.body.String()).WithStatus(rec.status)
	for key, values := range rec.header {
		res.Header.Del(key)
		for _, v := range values {
			res.Header.Add(key, v)
		}
	}

	return res
}

// recorder is a minimal http.ResponseWriter that keeps the answer in memory.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(status int)      { r.status = status }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
