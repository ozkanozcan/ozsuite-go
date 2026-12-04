package mollie

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/mollie"
	"go.laravel.com/console"
)

const webhookWritePermission = "webhooks.write"

// setupWebhookCommand is mollie:setup-webhook, the counterpart of the PHP command without its
// interactive prompts.
type setupWebhookCommand struct {
	pkg                         *Package
	name, url, events, testmode string
}

func (*setupWebhookCommand) Name() string { return "mollie:setup-webhook" }
func (*setupWebhookCommand) Description() string {
	return "Setup and create a webhook in your Mollie account"
}

func (c *setupWebhookCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.name, "name", "", "Webhook `name` (default: the application name)")
	flags.StringVar(&c.url, "url", "", "Public webhook `url` (required unless MOLLIE_WEBHOOKS_PATH is served at a known host)")
	flags.StringVar(&c.events, "events", "*", "Comma separated event `types`, or * for all")
	flags.StringVar(&c.testmode, "testmode", "yes", "Create the webhook in test mode: `yes` or no")
}

func (c *setupWebhookCommand) Run(ctx context.Context, out *console.Console) error {
	cfg := c.pkg.Config()
	client := c.pkg.Client()
	if client == nil {
		return errors.New("mollie: the package is not registered")
	}
	var events []string
	for _, e := range strings.Split(c.events, ",") {
		if e = strings.TrimSpace(e); e != "" {
			events = append(events, e)
		}
	}
	if len(events) == 0 {
		return console.Usagef("pass at least one event type with --events")
	}
	for _, e := range events {
		if !core.IsEventType(e) {
			return console.Usagef("unknown event type %q", e)
		}
	}
	if c.url == "" {
		return console.Usagef("pass the public webhook URL with --url, for example https://example.com%s", cfg.WebhooksPath)
	}
	test := !strings.EqualFold(c.testmode, "no")
	yes := map[bool]string{true: "yes", false: "no"}[test]
	out.Table([]string{"Name", "Url", "Events", "Testmode"}, [][]string{{c.name, c.url, strings.Join(events, ", "), yes}})

	if !core.IsAccessToken(cfg.Key) {
		out.Info("To automatically create the webhook, you need to provide an access token.")
		suggestManualCreation(out, cfg.WebhooksPath)

		return nil
	}
	granted, err := client.HasPermission(ctx, webhookWritePermission)
	if err != nil {
		return fmt.Errorf("could not read the permissions of the access token: %w", err)
	}
	if !granted {
		out.Warn("You do not have permission to create webhooks. You will need to create the webhook manually in the Mollie dashboard.")
		out.Warn("Or create an access token with the permission of " + webhookWritePermission)
		suggestManualCreation(out, cfg.WebhooksPath)

		return nil
	}

	hook, err := client.CreateWebhook(ctx, core.CreateWebhook{Name: c.name, URL: c.url, EventTypes: events, Testmode: &test})
	if err != nil {
		var api *core.APIError
		switch {
		case errors.As(err, &api) && api.Status == 422:
			out.Error("Failed to create webhook because Mollie rejected the request.")
			field := api.Field
			if field == "" {
				field = "request"
			}
			out.Line(field + ": " + api.Detail)
		case errors.Is(err, core.ErrRateLimited):
			out.Error("Failed to create webhook because Mollie rate limited the request.")
		default:
			out.Error("Failed to create webhook: " + err.Error())
		}

		return &console.ExitError{Code: 1}
	}
	out.Success("Webhook created successfully")
	secrets := append(append([]string(nil), cfg.SigningSecrets...), hook.WebhookSecret)
	out.Info("Add this secret to your .env file:")
	out.Line("MOLLIE_WEBHOOK_SIGNING_SECRETS=" + strings.Join(secrets, ","))

	return nil
}

func suggestManualCreation(out *console.Console, path string) {
	out.Line("Otherwise, you can create the webhook manually in the Mollie dashboard.")
	out.Line("The webhook path is: " + path)
	out.Info("Make sure to append the webhook secret to the .env file: MOLLIE_WEBHOOK_SIGNING_SECRETS=...")
}
