package mutlucell_test

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/mutlucell"
)

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  mutlucell.Config
		opts []mutlucell.Option
		is   error
	}{
		{"no username", mutlucell.Config{Password: "p"}, nil, mutlucell.ErrMissingCredentials},
		{"no password", mutlucell.Config{Username: "u"}, nil, mutlucell.ErrMissingCredentials},
		{"bad charset", mutlucell.Config{Username: "u", Password: "p", Charset: "x"}, nil, mutlucell.ErrInvalidCharset},
		{"bad originator", mutlucell.Config{Username: "u", Password: "p", Originator: "TWELVECHARS1"}, nil, mutlucell.ErrInvalidOriginator},
		{"negative timeout", mutlucell.Config{Username: "u", Password: "p", Timeout: -1}, nil, mutlucell.ErrInvalidConfig},
		{"bad proxy", mutlucell.Config{Username: "u", Password: "p", Proxy: "::"}, nil, mutlucell.ErrInvalidConfig},
		{"bad base url", mutlucell.Config{Username: "u", Password: "p"}, []mutlucell.Option{mutlucell.WithBaseURL("nope")}, mutlucell.ErrInvalidConfig},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mutlucell.New(tc.cfg, tc.opts...)
			if !errors.Is(err, mutlucell.ErrInvalidConfig) || !errors.Is(err, tc.is) {
				t.Errorf("New() error = %v, want ErrInvalidConfig and %v", err, tc.is)
			}
		})
	}

	if _, err := mutlucell.New(mutlucell.Config{Username: "u", Password: "p", Proxy: "http://proxy.local:3128"}); err != nil {
		t.Errorf("valid proxy rejected: %v", err)
	}
}

func TestConfigRedactsPassword(t *testing.T) {
	cfg := mutlucell.Config{Username: "u", Password: "s3cret-password"}
	for _, out := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg), fmt.Sprint(cfg)} {
		if strings.Contains(out, "s3cret-password") {
			t.Errorf("password leaked: %s", out)
		}
	}
}

func TestSendRequestShape(t *testing.T) {
	f := newFake(t, 200, " $34672#13.5\n")
	client := newClient(t, f)

	receipt, err := client.Send(context.Background(), mutlucell.Message{To: "0532 123 45 67", Text: "Şifreniz: ğüşiöç"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.ID != "34672" || receipt.Credits == nil || *receipt.Credits != 13.5 || receipt.Messages != 1 || receipt.Recipients != 1 {
		t.Errorf("receipt = %+v", receipt)
	}

	req := f.last(t)
	if req.Method != http.MethodPost || req.Path != "/smsgw-ws/sndblkex" {
		t.Errorf("request = %s %s", req.Method, req.Path)
	}
	if got := req.Header.Get("Content-Type"); got != "text/xml; charset=UTF-8" {
		t.Errorf("Content-Type = %q", got)
	}
	want := xmlDecl + `<smspack ka="user" pwd="secret-password" org="MYBRAND" charset="turkish">` +
		`<mesaj><metin>Şifreniz: ğüşiöç</metin><nums>905321234567</nums></mesaj></smspack>`
	if req.Body != want {
		t.Errorf("body =\n%s\nwant\n%s", req.Body, want)
	}
}

func TestSendReceiptWithoutCredits(t *testing.T) {
	client := newClient(t, newFake(t, 200, "$777"))

	receipt, err := client.Send(context.Background(), mutlucell.Message{To: "5321234567", Text: "x"})
	if err != nil || receipt.ID != "777" || receipt.Credits != nil {
		t.Errorf("receipt %+v, err %v", receipt, err)
	}

	client = newClient(t, newFake(t, 200, "$777#1,5"))
	receipt, err = client.Send(context.Background(), mutlucell.Message{To: "5321234567", Text: "x"})
	if err != nil || receipt.Credits == nil || *receipt.Credits != 1.5 {
		t.Errorf("comma credits: %+v, err %v", receipt, err)
	}
}

func TestSendManyIsOneMesajWithAllNumbers(t *testing.T) {
	f := newFake(t, 200, "$1#2")
	client := newClient(t, f, func(c *mutlucell.Config) { c.Originator = "" })

	receipt, err := client.SendMany(context.Background(), []string{"05321234567", "+905441234567", "5321234567"}, mutlucell.Message{Text: "Kampanya"})
	if err != nil || receipt.Messages != 1 || receipt.Recipients != 3 {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}
	want := xmlDecl + `<smspack ka="user" pwd="secret-password" charset="turkish">` +
		`<mesaj><metin>Kampanya</metin><nums>905321234567,905441234567,905321234567</nums></mesaj></smspack>`
	if got := f.last(t).Body; got != want {
		t.Errorf("body = %s", got)
	}
}

func TestSendBulkMakesOneMesajPerPair(t *testing.T) {
	f := newFake(t, 200, "$9#4")
	client := newClient(t, f)

	receipt, err := client.SendBulk(context.Background(), []mutlucell.Entry{
		{To: "5321234567", Text: "Ayşe, 10 TL"},
		{To: "0544 123 45 67", Text: "Mehmet, 20 TL"},
	}, mutlucell.Options{})
	if err != nil || receipt.Messages != 2 || receipt.Recipients != 2 {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}
	want := xmlDecl + `<smspack ka="user" pwd="secret-password" org="MYBRAND" charset="turkish">` +
		`<mesaj><metin>Ayşe, 10 TL</metin><nums>905321234567</nums></mesaj>` +
		`<mesaj><metin>Mehmet, 20 TL</metin><nums>905441234567</nums></mesaj></smspack>`
	if got := f.last(t).Body; got != want {
		t.Errorf("body = %s", got)
	}
}

func TestSendOptions(t *testing.T) {
	yes, no := true, false
	istanbul := time.FixedZone("custom", 5*60*60) // 14:30 here is 12:30 in Turkey

	tests := []struct {
		name   string
		mutate func(*mutlucell.Config)
		opts   mutlucell.Options
		attrs  string
	}{
		{"defaults", nil, mutlucell.Options{}, `org="MYBRAND" charset="turkish"`},
		{"originator override", nil, mutlucell.Options{Originator: " OTHER "}, `org="OTHER" charset="turkish"`},
		{"charset default sends none", nil, mutlucell.Options{Charset: mutlucell.CharsetDefault}, `org="MYBRAND"`},
		{"config charset default", func(c *mutlucell.Config) { c.Charset = mutlucell.CharsetDefault }, mutlucell.Options{}, `org="MYBRAND"`},
		{"unicode", nil, mutlucell.Options{Charset: mutlucell.CharsetUnicode}, `org="MYBRAND" charset="unicode"`},
		{
			"schedule in Turkey time without seconds", nil,
			mutlucell.Options{StartAt: time.Date(2026, 12, 4, 14, 30, 59, 0, istanbul), StopAt: time.Date(2026, 12, 4, 23, 5, 0, 0, time.UTC)},
			`org="MYBRAND" charset="turkish" tarih="2026-12-04 12:30" bitis="2026-12-05 02:05"`,
		},
		{"link from config", func(c *mutlucell.Config) { c.AppendUnsubscribeLink = true }, mutlucell.Options{}, `org="MYBRAND" charset="turkish" addLinkToEnd="true"`},
		{"link off per request", func(c *mutlucell.Config) { c.AppendUnsubscribeLink = true }, mutlucell.Options{AppendUnsubscribeLink: &no}, `org="MYBRAND" charset="turkish"`},
		{"link on per request", nil, mutlucell.Options{AppendUnsubscribeLink: &yes}, `org="MYBRAND" charset="turkish" addLinkToEnd="true"`},
		{"brand code from config", func(c *mutlucell.Config) { c.BrandCode = " B1 " }, mutlucell.Options{}, `org="MYBRAND" charset="turkish" brandCode="B1"`},
		{"brand code override", func(c *mutlucell.Config) { c.BrandCode = "B1" }, mutlucell.Options{BrandCode: "B2"}, `org="MYBRAND" charset="turkish" brandCode="B2"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, 200, "$1")
			var mutate []func(*mutlucell.Config)
			if tc.mutate != nil {
				mutate = append(mutate, tc.mutate)
			}
			client := newClient(t, f, mutate...)

			if _, err := client.Send(context.Background(), mutlucell.Message{To: "5321234567", Text: "x", Options: tc.opts}); err != nil {
				t.Fatal(err)
			}
			want := xmlDecl + `<smspack ka="user" pwd="secret-password" ` + tc.attrs + `>` +
				`<mesaj><metin>x</metin><nums>905321234567</nums></mesaj></smspack>`
			if got := f.last(t).Body; got != want {
				t.Errorf("body = %s\nwant   %s", got, want)
			}
		})
	}
}

func TestMarkupInTextAndAttributesIsEscaped(t *testing.T) {
	f := newFake(t, 200, "$1")
	client := newClient(t, f, func(c *mutlucell.Config) { c.Username = `a"b<c&d` })

	text := "</metin><x a='1'>&amp; \"q\"\x00\x08ü\tz"
	if _, err := client.Send(context.Background(), mutlucell.Message{To: "5321234567", Text: text}); err != nil {
		t.Fatal(err)
	}
	body := f.last(t).Body
	if strings.Contains(body, "<x ") || strings.Contains(body, "\x00") || strings.Contains(body, "\x08") {
		t.Errorf("markup or control characters survived: %q", body)
	}

	// The request must still be well-formed XML that decodes back to the original text.
	var doc struct {
		Ka    string `xml:"ka,attr"`
		Mesaj struct {
			Metin string `xml:"metin"`
		} `xml:"mesaj"`
	}
	if err := xml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("body is not well-formed: %v\n%s", err, body)
	}
	if doc.Ka != `a"b<c&d` || doc.Mesaj.Metin != "</metin><x a='1'>&amp; \"q\"ü\tz" {
		t.Errorf("decoded = %+v", doc)
	}
}

func TestLocalValidationHappensBeforeAnyRequest(t *testing.T) {
	f := newFake(t, 200, "$1")
	client := newClient(t, f)
	ctx := context.Background()

	tests := []struct {
		name string
		call func() error
		is   error
	}{
		{"no recipient", func() error { _, err := client.Send(ctx, mutlucell.Message{Text: "x"}); return err }, mutlucell.ErrMissingRecipient},
		{"blank recipient", func() error { _, err := client.Send(ctx, mutlucell.Message{Text: "x", To: "  "}); return err }, mutlucell.ErrMissingRecipient},
		{"empty text", func() error { _, err := client.Send(ctx, mutlucell.Message{To: "5321234567"}); return err }, mutlucell.ErrEmptyMessage},
		{"bad number", func() error {
			_, err := client.Send(ctx, mutlucell.Message{To: "212 123 45 67", Text: "x"})
			return err
		}, mutlucell.ErrInvalidPhone},
		{"one bad number fails all", func() error {
			_, err := client.SendMany(ctx, []string{"5321234567", "123"}, mutlucell.Message{Text: "x"})
			return err
		}, mutlucell.ErrInvalidPhone},
		{"no numbers", func() error { _, err := client.SendMany(ctx, nil, mutlucell.Message{Text: "x"}); return err }, mutlucell.ErrNothingToSend},
		{"no entries", func() error { _, err := client.SendBulk(ctx, nil, mutlucell.Options{}); return err }, mutlucell.ErrNothingToSend},
		{"empty bulk text", func() error {
			_, err := client.SendBulk(ctx, []mutlucell.Entry{{To: "5321234567", Text: ""}}, mutlucell.Options{})
			return err
		}, mutlucell.ErrEmptyMessage},
		{"bad bulk number", func() error {
			_, err := client.SendBulk(ctx, []mutlucell.Entry{{To: "x", Text: "t"}}, mutlucell.Options{})
			return err
		}, mutlucell.ErrInvalidPhone},
		{"bad charset", func() error {
			_, err := client.Send(ctx, mutlucell.Message{To: "5321234567", Text: "x", Options: mutlucell.Options{Charset: "latin1"}})
			return err
		}, mutlucell.ErrInvalidCharset},
		{"long originator", func() error {
			_, err := client.Send(ctx, mutlucell.Message{To: "5321234567", Text: "x", Options: mutlucell.Options{Originator: "TWELVECHARS1"}})
			return err
		}, mutlucell.ErrInvalidOriginator},
		{"turkish originator", func() error {
			_, err := client.SendBulk(ctx, []mutlucell.Entry{{To: "5321234567", Text: "x"}}, mutlucell.Options{Originator: "ŞİRKET"})
			return err
		}, mutlucell.ErrInvalidOriginator},
		{"too large", func() error {
			_, err := client.Send(ctx, mutlucell.Message{To: "5321234567", Text: strings.Repeat("a", 9*1024*1024)})
			return err
		}, mutlucell.ErrPayloadTooLarge},
		{"blacklist add no numbers", func() error { _, err := client.AddToBlacklist(ctx, nil); return err }, mutlucell.ErrNothingToSend},
		{"blacklist remove bad number", func() error { _, err := client.RemoveFromBlacklist(ctx, []string{"1"}); return err }, mutlucell.ErrInvalidPhone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if !errors.Is(err, tc.is) {
				t.Errorf("error = %v, want %v", err, tc.is)
			}
			var p permanenter
			if !errors.As(err, &p) || !p.Permanent() {
				t.Errorf("%v should be permanent", err)
			}
		})
	}
	if n := f.count(); n != 0 {
		t.Errorf("%d requests reached Mutlucell, want 0", n)
	}
}

func TestCancel(t *testing.T) {
	f := newFake(t, 200, "$12.5")
	client := newClient(t, f)

	refund, err := client.Cancel(context.Background(), "34672")
	if err != nil || refund != 12.5 {
		t.Fatalf("refund %v, err %v", refund, err)
	}
	req := f.last(t)
	if req.Path != "/smsgw-ws/cnclblkex" || req.Body != xmlDecl+`<smsiptal ka="user" pwd="secret-password" id="34672"></smsiptal>` {
		t.Errorf("request = %+v", req)
	}

	failed := newClient(t, newFake(t, 200, "27"))
	_, err = failed.Cancel(context.Background(), "1")
	if !errors.Is(err, &mutlucell.APIError{Endpoint: mutlucell.EndpointCancel, Code: "27"}) {
		t.Errorf("error = %v, want code 27 on the cancel endpoint", err)
	}
}

func TestBalance(t *testing.T) {
	f := newFake(t, 200, "$1250.5")
	client := newClient(t, f)

	balance, err := client.Balance(context.Background())
	if err != nil || balance.Credits != 1250.5 {
		t.Fatalf("balance %+v, err %v", balance, err)
	}
	req := f.last(t)
	if req.Path != "/smsgw-ws/gtcrdtex" || req.Body != xmlDecl+`<smskredi ka="user" pwd="secret-password"></smskredi>` {
		t.Errorf("request = %+v", req)
	}

	for _, answer := range []string{"$abc", "$", "$NaN"} {
		_, err := newClient(t, newFake(t, 200, answer)).Balance(context.Background())
		if !errors.Is(err, mutlucell.ErrUnexpectedResponse) {
			t.Errorf("answer %q: error = %v, want ErrUnexpectedResponse", answer, err)
		}
	}
}

func TestOriginators(t *testing.T) {
	f := newFake(t, 200, "MUTLUCELL\tDENEME\n")
	client := newClient(t, f)

	got, err := client.Originators(context.Background())
	if err != nil || !reflect.DeepEqual(got, []string{"MUTLUCELL", "DENEME"}) {
		t.Fatalf("originators %v, err %v", got, err)
	}
	req := f.last(t)
	if req.Path != "/smsgw-ws/gtorgex" || req.Body != xmlDecl+`<smsorig ka="user" pwd="secret-password"></smsorig>` {
		t.Errorf("request = %+v", req)
	}

	none, err := newClient(t, newFake(t, 200, "")).Originators(context.Background())
	if err != nil || len(none) != 0 {
		t.Errorf("empty answer: %v, %v", none, err)
	}
}

func TestReport(t *testing.T) {
	f := newFake(t, 200, "905321234567 3\n905441234567\t21\ngarbage\n905551234567 x\n905361234567 99999\n")
	client := newClient(t, f)

	got, err := client.Report(context.Background(), "34672")
	if err != nil {
		t.Fatal(err)
	}
	want := []mutlucell.DeliveryStatus{{Number: "905321234567", Code: 3}, {Number: "905441234567", Code: 21}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("report = %v, want %v", got, want)
	}
	req := f.last(t)
	if req.Path != "/smsgw-ws/gtblkrprtex" || req.Body != xmlDecl+`<smsrapor ka="user" pwd="secret-password" id="34672"></smsrapor>` {
		t.Errorf("request = %+v", req)
	}
}

func TestBlacklist(t *testing.T) {
	f := newFake(t, 200, "5334445566\n5334445567")
	got, err := newClient(t, f).Blacklist(context.Background())
	if err != nil || !reflect.DeepEqual(got, []string{"5334445566", "5334445567"}) {
		t.Fatalf("blacklist %v, err %v", got, err)
	}
	req := f.last(t)
	if req.Path != "/smsgw-ws/gtblklst" || req.Body != xmlDecl+`<blacklist ka="user" pwd="secret-password"></blacklist>` {
		t.Errorf("request = %+v", req)
	}
}

func TestBlacklistChanges(t *testing.T) {
	ctx := context.Background()
	creds := `ka="user" pwd="secret-password"`

	tests := []struct {
		name string
		call func(*mutlucell.Client) (*mutlucell.BlacklistResult, error)
		path string
		body string
	}{
		{"add", func(c *mutlucell.Client) (*mutlucell.BlacklistResult, error) {
			return c.AddToBlacklist(ctx, []string{"05321234567", "+905441234567"})
		}, "/smsgw-ws/addblklst", `<addblacklist ` + creds + `><nums>905321234567,905441234567</nums></addblacklist>`},
		{"remove", func(c *mutlucell.Client) (*mutlucell.BlacklistResult, error) {
			return c.RemoveFromBlacklist(ctx, []string{"5321234567"})
		}, "/smsgw-ws/dltblklst", `<dltblacklist ` + creds + `><nums>905321234567</nums></dltblacklist>`},
		{"clear", func(c *mutlucell.Client) (*mutlucell.BlacklistResult, error) {
			return c.ClearBlacklist(ctx)
		}, "/smsgw-ws/dltblklst", `<dltblacklist ` + creds + `><isAll>true</isAll></dltblacklist>`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, 200, "$346")
			result, err := tc.call(newClient(t, f))
			if err != nil || result.Count != 346 {
				t.Fatalf("result %+v, err %v", result, err)
			}
			req := f.last(t)
			if req.Path != tc.path || req.Body != xmlDecl+tc.body {
				t.Errorf("request = %+v", req)
			}
		})
	}

	_, err := newClient(t, newFake(t, 200, "$many")).ClearBlacklist(ctx)
	if !errors.Is(err, mutlucell.ErrUnexpectedResponse) {
		t.Errorf("error = %v, want ErrUnexpectedResponse", err)
	}
}

func TestSendRejectsAMalformedPackageID(t *testing.T) {
	for _, answer := range []string{"$#5", "$bad id#1", "$<html>"} {
		_, err := newClient(t, newFake(t, 200, answer)).Send(context.Background(), mutlucell.Message{To: "5321234567", Text: "x"})
		if !errors.Is(err, mutlucell.ErrUnexpectedResponse) {
			t.Errorf("answer %q: error = %v, want ErrUnexpectedResponse", answer, err)
		}
	}
}

func TestEveryErrorCodeComesBackAsTypedError(t *testing.T) {
	type call func(*mutlucell.Client) error
	ctx := context.Background()
	calls := map[mutlucell.Endpoint]call{
		mutlucell.EndpointSend: func(c *mutlucell.Client) error {
			_, err := c.Send(ctx, mutlucell.Message{To: "5321234567", Text: "x"})
			return err
		},
		mutlucell.EndpointCancel: func(c *mutlucell.Client) error { _, err := c.Cancel(ctx, "1"); return err },
		mutlucell.EndpointBalance: func(c *mutlucell.Client) error {
			_, err := c.Balance(ctx)
			return err
		},
		mutlucell.EndpointOriginators: func(c *mutlucell.Client) error { _, err := c.Originators(ctx); return err },
		mutlucell.EndpointReport:      func(c *mutlucell.Client) error { _, err := c.Report(ctx, "1"); return err },
		mutlucell.EndpointBlacklist:   func(c *mutlucell.Client) error { _, err := c.Blacklist(ctx); return err },
		mutlucell.EndpointBlacklistAdd: func(c *mutlucell.Client) error {
			_, err := c.AddToBlacklist(ctx, []string{"5321234567"})
			return err
		},
		mutlucell.EndpointBlacklistDelete: func(c *mutlucell.Client) error { _, err := c.ClearBlacklist(ctx); return err },
	}

	for endpoint, do := range calls {
		for _, code := range []string{"20", "21", "22", "23", "24", "25", "27", "30", "34"} {
			t.Run(string(endpoint)+"/"+code, func(t *testing.T) {
				err := do(newClient(t, newFake(t, 200, code+"\n")))

				var apiErr *mutlucell.APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("error = %v, want *APIError", err)
				}
				if apiErr.Code != code || apiErr.Endpoint != endpoint || apiErr.HTTPStatus != 200 {
					t.Errorf("APIError = %+v", apiErr)
				}
				wantPermanent := code != "24" && code != "25"
				if apiErr.Permanent() != wantPermanent {
					t.Errorf("Permanent() = %v, want %v", apiErr.Permanent(), wantPermanent)
				}
			})
		}
	}
}

func TestHTTPFailuresBecomeTransientAPIErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{"bad gateway page", 502, "<html>bad gateway</html>", "http_502"},
		{"empty body", 500, "", "http_500"},
		{"long digits", 200, "12345", "http_200"},
		{"bare code with error status", 403, "23", "23"},
		{"success status without dollar", 200, "OK", "http_200"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newClient(t, newFake(t, tc.status, tc.body)).Balance(context.Background())

			var apiErr *mutlucell.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != tc.code || apiErr.HTTPStatus != tc.status {
				t.Fatalf("error = %v", err)
			}
		})
	}

	// List answers that are not 2xx are errors even when the body looks like data.
	_, err := newClient(t, newFake(t, 503, "MUTLUCELL")).Originators(context.Background())
	var apiErr *mutlucell.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "http_503" || apiErr.Permanent() {
		t.Errorf("error = %v", err)
	}
}

func TestTransportErrorsAreTransientAndHideTheURL(t *testing.T) {
	f := newFake(t, 200, "$1")
	client := newClient(t, f)
	f.Close()

	_, err := client.Balance(context.Background())
	if err == nil {
		t.Fatal("expected a transport error")
	}
	var p permanenter
	if errors.As(err, &p) {
		t.Errorf("a transport error must not be permanent: %v", err)
	}
	if strings.Contains(err.Error(), f.URL) {
		t.Errorf("the URL leaked: %v", err)
	}
}

func TestContextCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release); srv.Close() })

	client, err := mutlucell.New(mutlucell.Config{Username: "u", Password: "p"}, mutlucell.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := client.Balance(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want context.DeadlineExceeded", err)
	}

	cancelled, stop := context.WithCancel(context.Background())
	stop()
	if _, err := client.Send(cancelled, mutlucell.Message{To: "5321234567", Text: "x"}); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestBaseURLTrailingSlash(t *testing.T) {
	f := newFake(t, 200, "$1")
	client, err := mutlucell.New(mutlucell.Config{Username: "u", Password: "p"}, mutlucell.WithBaseURL(f.URL+"//"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Balance(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Path; got != "/smsgw-ws/gtcrdtex" {
		t.Errorf("path = %q", got)
	}
}

type rewriteTransport struct {
	target string
	used   *bool
}

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	*rt.used = true
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host = "http", strings.TrimPrefix(rt.target, "http://")

	return http.DefaultTransport.RoundTrip(r2)
}

func TestWithHTTPClient(t *testing.T) {
	f := newFake(t, 200, "$5")
	used := false
	client, err := mutlucell.New(mutlucell.Config{Username: "u", Password: "p"},
		mutlucell.WithHTTPClient(&http.Client{Transport: rewriteTransport{target: f.URL, used: &used}}))
	if err != nil {
		t.Fatal(err)
	}

	balance, err := client.Balance(context.Background())
	if err != nil || balance.Credits != 5 || !used {
		t.Errorf("balance %+v, used %v, err %v", balance, used, err)
	}
}

func TestDefaultBaseURL(t *testing.T) {
	if mutlucell.DefaultBaseURL != "https://smsgw.mutlucell.com" {
		t.Errorf("DefaultBaseURL = %q", mutlucell.DefaultBaseURL)
	}
}

type recordHandler struct{ lines []string }

func (h *recordHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordHandler) Handle(_ context.Context, r slog.Record) error {
	line := r.Message
	r.Attrs(func(a slog.Attr) bool { line += " " + a.String(); return true })
	h.lines = append(h.lines, line)

	return nil
}
func (h *recordHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordHandler) WithGroup(string) slog.Handler      { return h }

func TestLoggerNeverSeesTextOrPassword(t *testing.T) {
	handler := &recordHandler{}
	f := newFake(t, 200, "$1")
	client, err := mutlucell.New(mutlucell.Config{Username: "user", Password: "secret-password", Originator: "MYBRAND"},
		mutlucell.WithBaseURL(f.URL), mutlucell.WithLogger(slog.New(handler)))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := client.Send(context.Background(), mutlucell.Message{To: "0532 123 45 67", Text: "gizli metin"}); err != nil {
		t.Fatal(err)
	}
	if len(handler.lines) != 1 {
		t.Fatalf("%d log lines, want 1", len(handler.lines))
	}
	line := handler.lines[0]
	for _, secret := range []string{"secret-password", "gizli metin", "5321234567"} {
		if strings.Contains(line, secret) {
			t.Errorf("log line leaks %q: %s", secret, line)
		}
	}
	if !strings.Contains(line, "MYBRAND") {
		t.Errorf("log line = %s", line)
	}
}

func TestConfigAccessorKeepsDefaults(t *testing.T) {
	client, err := mutlucell.New(mutlucell.Config{Username: "u", Password: "p", Originator: " BRAND "})
	if err != nil {
		t.Fatal(err)
	}
	if cfg := client.Config(); cfg.Charset != mutlucell.CharsetTurkish || cfg.Originator != "BRAND" {
		t.Errorf("config = %v", cfg)
	}
}
