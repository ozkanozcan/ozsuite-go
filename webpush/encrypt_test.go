package webpush_test

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"errors"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/webpush"
)

// The example of RFC 8291 section 5 and Appendix A.
const (
	rfcPlaintext  = "When I grow up, I want to be a watermelon"
	rfcASPrivate  = "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"
	rfcASPublic   = "BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8"
	rfcUAPrivate  = "q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"
	rfcUAPublic   = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	rfcSalt       = "DGv6ra1nlYgDCS1FRnbzlw"
	rfcAuthSecret = "BTBZMqHH6r4Tts7J_aSIgg"
	rfcBody       = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml" +
		"mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT" +
		"pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
)

func rfcSender(t *testing.T) *ecdh.PrivateKey {
	t.Helper()
	key, err := ecdh.P256().NewPrivateKey(b64(t, rfcASPrivate))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(key.PublicKey().Bytes(), b64(t, rfcASPublic)) {
		t.Fatal("the RFC sender public key does not match its private key")
	}

	return key
}

func TestEncryptMatchesRFC8291Example(t *testing.T) {
	body, err := webpush.Encrypt([]byte(rfcPlaintext), b64(t, rfcUAPublic), b64(t, rfcAuthSecret), 0, rfcSender(t), b64(t, rfcSalt))
	if err != nil {
		t.Fatal(err)
	}

	if want := b64(t, rfcBody); !bytes.Equal(body, want) {
		t.Fatalf("encrypted body differs from RFC 8291 section 5:\n got %x\nwant %x", body, want)
	}
	if len(body) != 144 {
		t.Errorf("length = %d, want 144 (86-byte header + 58 bytes)", len(body))
	}
}

func TestClientSendsTheRFC8291BodyWithoutPadding(t *testing.T) {
	service := newPushService(t, nil)
	client := newClient(t, webpush.Config{Padding: webpush.NoPadding})
	webpush.FixEntropy(client, rfcSender(t), b64(t, rfcSalt))

	sub := webpush.Subscription{Endpoint: service.URL + "/push/JzLQ3raZJfFBR0aqvOMsLrt54w4rJUsV", P256DH: rfcUAPublic, Auth: rfcAuthSecret}
	if _, err := client.Send(context.Background(), sub, []byte(rfcPlaintext), webpush.Options{}); err != nil {
		t.Fatal(err)
	}

	got := service.received()
	if len(got) != 1 || !bytes.Equal(got[0].Body, b64(t, rfcBody)) {
		t.Fatalf("the push service did not receive the RFC body: %x", got[0].Body)
	}
	if got[0].Header.Get("Content-Length") != "144" && got[0].Header.Get("Content-Length") != "" {
		t.Errorf("Content-Length = %q", got[0].Header.Get("Content-Length"))
	}

	// The RFC receiver key decrypts it back.
	receiver, err := ecdh.P256().NewPrivateKey(b64(t, rfcUAPrivate))
	if err != nil {
		t.Fatal(err)
	}
	padded, payload, err := (&browser{private: receiver, auth: b64(t, rfcAuthSecret)}).decrypt(got[0].Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != rfcPlaintext || len(padded) != len(rfcPlaintext)+1 {
		t.Errorf("payload %q, padded length %d", payload, len(padded))
	}
}

func TestPaddingModes(t *testing.T) {
	payload := []byte(`{"title":"Approved!"}`)
	for name, tc := range map[string]struct {
		padding webpush.Padding
		want    int
	}{
		"automatic (true)":  {webpush.PadCompat, webpush.CompatPaddingLength},
		"none (false)":      {webpush.NoPadding, len(payload) + 1},
		"byte count":        {webpush.PadTo(100), 100},
		"shorter than body": {webpush.PadTo(5), len(payload) + 1},
		"maximum":           {webpush.PadTo(webpush.MaxPayloadLength), webpush.MaxPayloadLength},
	} {
		t.Run(name, func(t *testing.T) {
			service := newPushService(t, nil)
			client := newClient(t, webpush.Config{Padding: tc.padding})
			b := newBrowser(t)

			if _, err := client.Send(context.Background(), b.subscription(service.URL+"/sub"), payload, webpush.Options{}); err != nil {
				t.Fatal(err)
			}
			padded, got, err := b.decrypt(service.received()[0].Body)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, payload) || len(padded) != tc.want {
				t.Errorf("payload %q, padded length %d, want %d", got, len(padded), tc.want)
			}
			if tail := padded[len(payload)+1:]; strings.Trim(string(tail), "\x00") != "" {
				t.Error("padding is not zeros")
			}
		})
	}
}

func TestParsePadding(t *testing.T) {
	for in, want := range map[string]webpush.Padding{
		"": webpush.PadCompat, "true": webpush.PadCompat, "false": webpush.NoPadding, "0": webpush.NoPadding, "3000": webpush.PadTo(3000),
	} {
		got, err := webpush.ParsePadding(in)
		if err != nil || got != want {
			t.Errorf("ParsePadding(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"maybe", "-5", "5000"} {
		if _, err := webpush.ParsePadding(in); !errors.Is(err, webpush.ErrInvalidConfig) {
			t.Errorf("ParsePadding(%q) error = %v", in, err)
		}
	}
	if webpush.NoPadding.Length() != 0 || webpush.PadCompat.Length() != 2820 {
		t.Error("Length")
	}
}

func TestPayloadSizeLimit(t *testing.T) {
	service := newPushService(t, nil)
	client := newClient(t, webpush.Config{})
	b := newBrowser(t)
	sub := b.subscription(service.URL + "/sub")

	exact := bytes.Repeat([]byte("a"), webpush.MaxPayloadLength)
	if _, err := client.Send(context.Background(), sub, exact, webpush.Options{}); err != nil {
		t.Fatalf("a %d-byte payload must fit: %v", len(exact), err)
	}
	if body := service.received()[0].Body; len(body) != 86+webpush.MaxPayloadLength+1+16 {
		t.Errorf("body length %d", len(body))
	}

	_, err := client.Send(context.Background(), sub, append(exact, 'a'), webpush.Options{})
	if !errors.Is(err, webpush.ErrPayloadTooLarge) || !webpush.IsPermanent(err) {
		t.Errorf("error = %v", err)
	}
}
