package webpush_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/webpush"
)

func TestSendRequestShape(t *testing.T) {
	service := newPushService(t, nil)
	keys := newKeys(t)
	now := time.Unix(1_800_000_000, 0)
	client := newClient(t, webpush.Config{Subject: "https://example.com", Keys: keys}, webpush.WithClock(func() time.Time { return now }))
	b := newBrowser(t)

	message := webpush.NewMessage().WithTitle("Approved!").WithBody("Your account was approved!").
		WithTTL(1000).WithUrgency(webpush.UrgencyHigh).WithTopic("account-1")
	report, err := client.SendMessage(context.Background(), b.subscription(service.URL+"/push/abc"), message)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Success() || report.Expired() || report.Status != 201 || report.Location != "/messages/1" || report.Endpoint != service.URL+"/push/abc" {
		t.Errorf("report = %+v", report)
	}

	req := service.received()[0]
	if req.Method != http.MethodPost || req.Path != "/push/abc" {
		t.Errorf("%s %s", req.Method, req.Path)
	}
	for name, want := range map[string]string{
		"Content-Encoding": "aes128gcm", "Content-Type": "application/octet-stream",
		"Ttl": "1000", "Urgency": "high", "Topic": "account-1",
	} {
		if got := req.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	token, key, _ := strings.Cut(strings.TrimPrefix(req.Header.Get("Authorization"), "vapid t="), ", k=")
	if key != keys.PublicKey() {
		t.Errorf("k = %q, want the VAPID public key", key)
	}
	claims := verifyJWT(t, token, keys.PublicKeyBytes()).claims
	if claims["aud"] != service.URL || claims["sub"] != "https://example.com" ||
		claims["exp"] != float64(now.Add(12*time.Hour).Unix()) {
		t.Errorf("claims = %v (aud must be the endpoint origin %s)", claims, service.URL)
	}

	_, payload, err := b.decrypt(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != `{"title":"Approved!","body":"Your account was approved!"}` {
		t.Errorf("payload = %s", payload)
	}
}

func TestDefaultsAndEmptyPayload(t *testing.T) {
	service := newPushService(t, nil)
	client := newClient(t, webpush.Config{})

	// No payload: no keys needed, no body, no Content-Encoding.
	sub := webpush.Subscription{Endpoint: service.URL + "/ping"}
	if _, err := client.Send(context.Background(), sub, nil, webpush.Options{}); err != nil {
		t.Fatal(err)
	}
	req := service.received()[0]
	if len(req.Body) != 0 || req.Header.Get("Content-Encoding") != "" || req.Header.Get("Ttl") != "2419200" ||
		req.Header.Get("Urgency") != "" || req.Header.Get("Topic") != "" {
		t.Errorf("headers %v, body %d bytes", req.Header, len(req.Body))
	}

	// A payload without keys is refused before any request.
	if _, err := client.Send(context.Background(), sub, []byte("x"), webpush.Options{}); !errors.Is(err, webpush.ErrInvalidSubscription) {
		t.Errorf("error = %v", err)
	}
	zero := 0
	if _, err := client.Send(context.Background(), newBrowser(t).subscription(service.URL+"/z"), []byte("x"), webpush.Options{TTL: &zero}); err != nil {
		t.Fatal(err)
	}
	if got := service.received()[1].Header.Get("Ttl"); got != "0" {
		t.Errorf("TTL 0 sent as %q", got)
	}
}

func TestVAPIDHeadersAreReusedPerOrigin(t *testing.T) {
	service := newPushService(t, nil)
	now := time.Unix(1_800_000_000, 0)
	client := newClient(t, webpush.Config{}, webpush.WithClock(func() time.Time { return now }))
	b := newBrowser(t)

	send := func(path string) string {
		if _, err := client.Send(context.Background(), b.subscription(service.URL+path), []byte("x"), webpush.Options{}); err != nil {
			t.Fatal(err)
		}
		all := service.received()

		return all[len(all)-1].Header.Get("Authorization")
	}

	first := send("/a")
	if send("/b") != first {
		t.Error("the same origin should reuse the VAPID header")
	}
	now = now.Add(7 * time.Hour) // past half of the 12h lifetime
	if send("/c") == first {
		t.Error("an old header should be replaced")
	}
}

func TestStatusReports(t *testing.T) {
	for _, tc := range []struct {
		status           int
		success, expired bool
		permanent, isAPI bool
		retryAfter       time.Duration
	}{
		{status: 201, success: true},
		{status: 200, success: true},
		{status: 404, expired: true, permanent: true, isAPI: true},
		{status: 410, expired: true, permanent: true, isAPI: true},
		{status: 413, permanent: true, isAPI: true},
		{status: 429, isAPI: true, retryAfter: 30 * time.Second},
		{status: 500, isAPI: true},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			service := newPushService(t, func(string) (int, string) { return tc.status, "push service says " + fmt.Sprint(tc.status) })
			client := newClient(t, webpush.Config{})

			report, err := client.Send(context.Background(), newBrowser(t).subscription(service.URL+"/s"), []byte("hi"), webpush.Options{})
			if report == nil || report.Status != tc.status || report.Success() != tc.success || report.Expired() != tc.expired {
				t.Fatalf("report = %+v", report)
			}
			if !errors.Is(report.Err, err) {
				t.Error("the returned error must be the report's error")
			}
			if tc.success {
				if err != nil {
					t.Fatal(err)
				}
				return
			}

			var apiErr *webpush.APIError
			if !errors.As(err, &apiErr) || apiErr.Status != tc.status || apiErr.Expired() != tc.expired ||
				apiErr.Permanent() != tc.permanent || webpush.IsPermanent(err) != tc.permanent || apiErr.RetryAfter != tc.retryAfter {
				t.Fatalf("error = %#v", err)
			}
			if errors.Is(err, webpush.ErrExpired) != tc.expired {
				t.Error("errors.Is(err, ErrExpired)")
			}
			if !strings.Contains(report.Body, "push service says") || apiErr.Origin != service.URL {
				t.Errorf("body %q origin %q", report.Body, apiErr.Origin)
			}
			if strings.Contains(err.Error(), "/s") {
				t.Errorf("the error leaks the endpoint path: %v", err)
			}
		})
	}
}

func TestLongBodiesAreCut(t *testing.T) {
	service := newPushService(t, func(string) (int, string) { return 400, strings.Repeat("x", 5000) })
	report, _ := newClient(t, webpush.Config{}).Send(context.Background(), newBrowser(t).subscription(service.URL+"/s"), []byte("hi"), webpush.Options{})
	if len(report.Body) != 512 {
		t.Errorf("body excerpt is %d bytes", len(report.Body))
	}
}

func TestContextCancellation(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	sub := newBrowser(t).subscription(slow.URL + "/secret-token")
	report, err := newClient(t, webpush.Config{}).Send(ctx, sub, []byte("hi"), webpush.Options{})
	if !errors.Is(err, context.DeadlineExceeded) || report.Status != 0 || report.Success() {
		t.Fatalf("error = %v, report = %+v", err, report)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("the transport error leaks the endpoint: %v", err)
	}
}

func TestLocalValidation(t *testing.T) {
	service := newPushService(t, nil)
	client := newClient(t, webpush.Config{})
	good := newBrowser(t).subscription(service.URL + "/s")

	unknown := good
	unknown.ContentEncoding = "br"
	badKey := good
	badKey.P256DH = "AAAA"
	badAuth := good
	badAuth.Auth = "AAAA"

	for name, tc := range map[string]struct {
		sub  webpush.Subscription
		opts webpush.Options
		want error
	}{
		"unknown encoding": {unknown, webpush.Options{}, webpush.ErrUnsupportedEncoding},
		"bad p256dh":       {badKey, webpush.Options{}, webpush.ErrInvalidSubscription},
		"bad auth":         {badAuth, webpush.Options{}, webpush.ErrInvalidSubscription},
		"relative":         {webpush.Subscription{Endpoint: "push/1"}, webpush.Options{}, webpush.ErrInvalidSubscription},
		"urgency":          {good, webpush.Options{Urgency: "asap"}, webpush.ErrInvalidOptions},
		"topic":            {good, webpush.Options{Topic: "not valid!"}, webpush.ErrInvalidOptions},
	} {
		_, err := client.Send(context.Background(), tc.sub, []byte("hi"), tc.opts)
		if !errors.Is(err, tc.want) || !webpush.IsPermanent(err) {
			t.Errorf("%s: error = %v, want %v", name, err, tc.want)
		}
	}
	if n := len(service.received()); n != 0 {
		t.Errorf("%d requests reached the push service", n)
	}

	// A legacy aesgcm subscription is sent to, encrypted as aes128gcm.
	b := newBrowser(t)
	legacy := b.subscription(service.URL + "/legacy")
	legacy.ContentEncoding = webpush.AESGCM
	if err := legacy.Validate(); err != nil {
		t.Fatalf("aesgcm must validate: %v", err)
	}
	if _, err := client.Send(context.Background(), legacy, []byte("legacy"), webpush.Options{}); err != nil {
		t.Fatalf("aesgcm: %v", err)
	}
	sent := service.received()[0]
	if sent.Header.Get("Content-Encoding") != "aes128gcm" || sent.Header.Get("Encryption") != "" || sent.Header.Get("Crypto-Key") != "" {
		t.Errorf("aesgcm headers = %v", sent.Header)
	}
	if _, payload, err := b.decrypt(sent.Body); err != nil || string(payload) != "legacy" {
		t.Errorf("aesgcm payload %q: %v", payload, err)
	}

	upper := good
	upper.ContentEncoding = "AES128GCM"
	if _, err := client.Send(context.Background(), upper, []byte("hi"), webpush.Options{}); err != nil {
		t.Errorf("aes128gcm in capitals: %v", err)
	}
}

func TestSendMany(t *testing.T) {
	var inFlight, peak atomic.Int32
	service := newPushService(t, func(path string) (int, string) {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		if path == "/gone" {
			return 410, ""
		}

		return 201, ""
	})
	client := newClient(t, webpush.Config{MaxConcurrency: 2})

	var subs []webpush.Subscription
	browsers := map[string]*browser{}
	for _, path := range []string{"/a", "/b", "/gone", "/c", "/d"} {
		b := newBrowser(t)
		browsers[path] = b
		subs = append(subs, b.subscription(service.URL+path))
	}
	reports := client.SendMany(context.Background(), subs, []byte(`{"title":"Hi"}`), webpush.Options{})

	if len(reports) != 5 {
		t.Fatalf("%d reports", len(reports))
	}
	for i, report := range reports {
		if report.Endpoint != subs[i].Endpoint {
			t.Errorf("report %d is for %s", i, report.Endpoint)
		}
		if gone := strings.HasSuffix(report.Endpoint, "/gone"); report.Expired() != gone || report.Success() == gone {
			t.Errorf("report %d = %+v", i, report)
		}
	}
	if peak.Load() > 2 {
		t.Errorf("%d requests ran at once, the limit is 2", peak.Load())
	}

	// Each subscription gets its own encryption.
	for _, req := range service.received() {
		if _, payload, err := browsers[req.Path].decrypt(req.Body); err != nil || string(payload) != `{"title":"Hi"}` {
			t.Errorf("%s: %q %v", req.Path, payload, err)
		}
	}
}

func TestNewValidatesTheConfig(t *testing.T) {
	keys := newKeys(t)
	for name, tc := range map[string]struct {
		cfg  webpush.Config
		want error
	}{
		"no subject":  {webpush.Config{Keys: keys}, webpush.ErrInvalidSubject},
		"bad subject": {webpush.Config{Subject: "admin", Keys: keys}, webpush.ErrInvalidSubject},
		"no keys":     {webpush.Config{Subject: "https://example.com"}, webpush.ErrMissingVAPIDKeys},
		"half keys":   {webpush.Config{Subject: "https://example.com", PublicKey: keys.PublicKey()}, webpush.ErrMissingVAPIDKeys},
		"bad keys":    {webpush.Config{Subject: "https://example.com", PublicKey: "x", PrivateKey: "y"}, webpush.ErrInvalidVAPIDKeys},
		"padding":     {webpush.Config{Subject: "https://example.com", Keys: keys, Padding: 5000}, webpush.ErrInvalidConfig},
		"expiration":  {webpush.Config{Subject: "https://example.com", Keys: keys, Expiration: 25 * time.Hour}, webpush.ErrInvalidConfig},
		"concurrency": {webpush.Config{Subject: "https://example.com", Keys: keys, MaxConcurrency: -1}, webpush.ErrInvalidConfig},
	} {
		if _, err := webpush.New(tc.cfg); !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v", name, err, tc.want)
		}
	}

	cfg := webpush.Config{Subject: "https://example.com", PublicKey: keys.PublicKey(), PrivateKey: keys.PrivateKey()}
	client, err := webpush.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if client.Keys().PublicKey() != keys.PublicKey() {
		t.Error("Keys")
	}
	if text := fmt.Sprintf("%v %#v", cfg, cfg); strings.Contains(text, keys.PrivateKey()) {
		t.Errorf("config leaks the private key: %s", text)
	}
}

func TestParseSubscription(t *testing.T) {
	keys := newBrowser(t).subscription("https://push.example.net/x")
	sub, err := webpush.ParseSubscription([]byte(`{"endpoint":"https://push.example.net/x","expirationTime":null,"keys":{"p256dh":"` + keys.P256DH + `","auth":"` + keys.Auth + `"}}`))
	if err != nil || sub != keys {
		t.Fatalf("sub = %+v, %v", sub, err)
	}
	if sub.Encoding() != webpush.AES128GCM {
		t.Error("the default encoding is aes128gcm")
	}
	if legacy, err := webpush.ParseSubscription([]byte(`{"endpoint":"https://push.example.net/x","keys":{"p256dh":"` + keys.P256DH + `","auth":"` + keys.Auth + `"},"contentEncoding":"aesgcm"}`)); err != nil || legacy.Encoding() != webpush.AESGCM {
		t.Errorf("aesgcm: %+v %v", legacy, err)
	}
	if _, err := webpush.ParseSubscription([]byte(`{"endpoint":"https://push.example.net/x","keys":{"p256dh":"` + keys.P256DH + `","auth":"` + keys.Auth + `"},"contentEncoding":"br"}`)); !errors.Is(err, webpush.ErrUnsupportedEncoding) {
		t.Errorf("br: %v", err)
	}
	if _, err := webpush.ParseSubscription([]byte(`not json`)); !errors.Is(err, webpush.ErrInvalidSubscription) {
		t.Errorf("not json: %v", err)
	}
}
