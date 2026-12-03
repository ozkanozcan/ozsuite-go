package xssprotection

import "go.laravel.com/web"

// MaliciousInputFound is the event [CleanInput] dispatches when it found
// malicious input and [Config.DispatchEvent] is on. It is dispatched before the
// request is terminated, when [Config.Terminate] is on.
//
//	event.Listen(func(ctx context.Context, e xssprotection.MaliciousInputFound) error {
//		slog.WarnContext(ctx, "Malicious input.", "keys", e.SanitizedKeys, "ip", e.Request.IP())
//		return nil
//	})
type MaliciousInputFound struct {
	// SanitizedKeys are the dot paths of the values that were malicious,
	// sorted: "comment", "items.0.title".
	SanitizedKeys []string
	// Original holds the value each of those keys had before cleaning. In
	// the PHP package this is a clone of the whole request.
	Original map[string]any
	// Request is the request. Its input is the sanitized input.
	Request *web.Request
}
