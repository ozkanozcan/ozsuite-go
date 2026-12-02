package sendgrid

import (
	"context"
	"errors"
	"fmt"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/sendgrid"
	"go.laravel.com/mail"
)

// Transport is a [mail.Transport] that delivers a rendered email through
// SendGrid's v3 Mail Send API. Register installs it as the "sendgrid" mailer;
// build one yourself with [NewTransport] to register it under another name.
type Transport struct {
	client *core.Client
	// err is returned by every Send when there is no client (missing API key).
	err error
}

// NewTransport returns a transport that sends with client.
func NewTransport(client *Client) *Transport { return &Transport{client: client} }

func newTransport(cfg Config) (*Transport, error) {
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)

	var opts []core.Option
	if base := strings.TrimSpace(cfg.BaseURL); base != "" {
		opts = append(opts, core.WithBaseURL(base))
	}

	client, err := core.New(cfg.Config, opts...)
	if err != nil {
		return nil, err
	}

	return &Transport{client: client}, nil
}

// Send converts email to a SendGrid payload and delivers it. It returns the
// core module's sentinel errors for an email SendGrid would refuse locally
// (all permanent), and a [*mail.RejectedError] that wraps an [*APIError] when
// SendGrid answers with a non-2xx status, so a queued email fails without
// retries on a 4xx other than 408, 409 and 429 and retries otherwise.
func (t *Transport) Send(ctx context.Context, email *mail.Email) error {
	if t.client == nil {
		if t.err != nil {
			return t.err
		}

		return errors.New("sendgrid: the transport has no client")
	}

	msg, err := build(ctx, email)
	if err != nil {
		return err
	}

	_, err = t.client.Send(ctx, msg)

	var api *core.APIError
	if errors.As(err, &api) {
		return &mail.RejectedError{Provider: "SendGrid", Status: api.Status, Err: api}
	}

	return err
}

// build converts a rendered Laravel Go email to a core Mail.
func build(ctx context.Context, email *mail.Email) (core.Mail, error) {
	m := core.Mail{
		From:    address(email.From),
		ReplyTo: addresses(email.ReplyTo),
		To:      addresses(email.To),
		CC:      addresses(email.CC),
		BCC:     addresses(email.BCC),
		Subject: email.Subject,
		Text:    email.Text,
		HTML:    email.HTML,
		Headers: email.Headers,
		Tags:    email.Tags,
	}

	remaining := int64(mail.AttachmentLimit)
	for _, file := range email.Attachments {
		data, err := file.Read(ctx)
		if err != nil {
			return core.Mail{}, fmt.Errorf("sendgrid: reading the attachment %s: %w", file.Name(), err)
		}
		if remaining -= int64(len(data)); remaining < 0 {
			return core.Mail{}, fmt.Errorf("sendgrid: the attachment %s takes the email's attachments over %d MiB", file.Name(), mail.AttachmentLimit>>20)
		}
		m.Attachments = append(m.Attachments, core.Attachment{
			Content:   data,
			Filename:  file.Name(),
			Type:      file.ContentType(),
			ContentID: file.ContentID(),
		})
	}

	opts, _, err := email.Option[Options]()
	if err != nil {
		return core.Mail{}, fmt.Errorf("sendgrid: reading the SendGrid options: %w", err)
	}
	m.Options = core.Options(opts)

	return m, nil
}

func address(a mail.Address) core.Address { return core.Address{Email: a.Email, Name: a.Name} }

func addresses(list []mail.Address) []core.Address {
	out := make([]core.Address, len(list))
	for i, a := range list {
		out[i] = address(a)
	}

	return out
}
