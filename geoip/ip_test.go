package geoip_test

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestParseIP(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "8.8.8.8", want: "8.8.8.8"},
		{in: "  8.8.8.8 \n", want: "8.8.8.8"},
		{in: "::ffff:8.8.8.8", want: "8.8.8.8"},
		{in: "2606:4700:4700::1111", want: "2606:4700:4700::1111"},
		{in: "fe80::1%eth0", want: "fe80::1"},
		{in: "", wantErr: true},
		{in: "not an ip", wantErr: true},
		{in: "8.8.8.8:80", wantErr: true},
		{in: "256.1.1.1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := geoip.ParseIP(tt.in)
			if tt.wantErr {
				if !errors.Is(err, geoip.ErrInvalidIP) {
					t.Fatalf("err = %v, want ErrInvalidIP", err)
				}

				return
			}
			if err != nil || got.String() != tt.want {
				t.Fatalf("ParseIP = %v, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestIsPublic(t *testing.T) {
	private := []string{
		"127.0.0.1", "10.1.2.3", "192.168.0.5", "172.16.0.1", "172.31.255.255", "169.254.1.1", "0.0.0.0", "0.1.2.3",
		"100.64.0.1", "100.127.255.255", "192.0.0.8", "192.0.2.1", "198.18.0.1", "198.19.255.255", "198.51.100.7",
		"203.0.113.9", "224.0.0.1", "239.255.255.250", "240.0.0.1", "255.255.255.255",
		"::1", "::", "fe80::1", "fd00::1", "fc00::1", "ff02::1", "2001:db8::1", "::ffff:10.0.0.1",
	}
	for _, ip := range private {
		if geoip.IsPublic(netip.MustParseAddr(ip)) {
			t.Errorf("%s should not be public", ip)
		}
	}

	public := []string{
		"8.8.8.8", "81.2.69.142", "2.125.160.216", "100.63.255.255", "100.128.0.1", "172.15.0.1", "172.32.0.1",
		"198.17.255.255", "198.20.0.1", "192.0.1.1", "2606:4700:4700::1111", "::ffff:8.8.8.8", "2001:4860:4860::8888",
	}
	for _, ip := range public {
		if !geoip.IsPublic(netip.MustParseAddr(ip)) {
			t.Errorf("%s should be public", ip)
		}
	}

	if geoip.IsPublic(netip.Addr{}) {
		t.Error("the zero address should not be public")
	}
}
