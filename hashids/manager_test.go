package hashids_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/hashids"
)

const testSalt = "this is my salt"

func newManager(t *testing.T) *hashids.Manager {
	t.Helper()
	m, err := hashids.NewManager(hashids.ManagerConfig{Connections: map[string]hashids.ConnectionConfig{
		"main":   {Salt: testSalt},
		"padded": {Salt: testSalt, Length: 12},
		"custom": {Salt: testSalt, Alphabet: customAlphabet},
	}})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

func TestManagerConnectionsHaveTheirOwnSettings(t *testing.T) {
	t.Parallel()

	m := newManager(t)
	if m.Default().Name() != "main" {
		t.Errorf("default = %q", m.Default().Name())
	}
	if got := m.EncodeOne(2147483647); got != "ykJWW1g" {
		t.Errorf("EncodeOne = %q", got)
	}
	padded, err := m.Connection("padded")
	if err != nil || padded.EncodeOne(1) != "DngB0NV05ev1" {
		t.Errorf("padded = %v, %v", padded, err)
	}
	custom, _ := m.Connection("custom")
	id := custom.EncodeOne(1)
	if strings.Trim(id, customAlphabet) != "" {
		t.Errorf("custom id %q has foreign characters", id)
	}
	if n, err := custom.DecodeOne(id); err != nil || n != 1 {
		t.Errorf("custom decode = %d, %v", n, err)
	}
	if c, err := m.Connection(""); err != nil || c != m.Default() {
		t.Errorf("empty name must give the default connection")
	}
	if names := m.Names(); !slices.Equal(names, []string{"custom", "main", "padded"}) {
		t.Errorf("names = %v", names)
	}
}

func TestManagerDefaultMethods(t *testing.T) {
	t.Parallel()

	m := newManager(t)
	multi, err := m.Encode([]uint64{1, 2, 3})
	if err != nil || multi != "laHquq" {
		t.Fatalf("Encode = %q, %v", multi, err)
	}
	if dec, err := m.Decode(multi); err != nil || !slices.Equal(dec, []uint64{1, 2, 3}) {
		t.Errorf("Decode = %v, %v", dec, err)
	}
	if n, err := m.DecodeOne(m.EncodeOne(9)); err != nil || n != 9 {
		t.Errorf("DecodeOne = %d, %v", n, err)
	}
	hex, err := m.EncodeHex("507f1f77bcf86cd799439011")
	if err != nil {
		t.Fatal(err)
	}
	if back, err := m.DecodeHex(hex); err != nil || back != "507f1f77bcf86cd799439011" {
		t.Errorf("DecodeHex = %q, %v", back, err)
	}
}

func TestManagerChangedDefault(t *testing.T) {
	t.Parallel()

	m, err := hashids.NewManager(hashids.ManagerConfig{
		Default: "padded",
		Connections: map[string]hashids.ConnectionConfig{
			"main": {}, "padded": {Length: 8},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Default().Name() != "padded" || len(m.EncodeOne(1)) < 8 {
		t.Errorf("default = %q, id %q", m.Default().Name(), m.EncodeOne(1))
	}
}

func TestManagerErrors(t *testing.T) {
	t.Parallel()

	m := newManager(t)
	_, err := m.Connection("nope")
	if !errors.Is(err, hashids.ErrUnknownConnection) || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("unknown connection err = %v", err)
	}

	_, err = hashids.NewManager(hashids.ManagerConfig{Default: "nope", Connections: map[string]hashids.ConnectionConfig{"main": {}}})
	if !errors.Is(err, hashids.ErrUnknownConnection) {
		t.Errorf("missing default err = %v", err)
	}
	_, err = hashids.NewManager(hashids.ManagerConfig{})
	if !errors.Is(err, hashids.ErrUnknownConnection) {
		t.Errorf("empty config err = %v", err)
	}

	_, err = hashids.NewManager(hashids.ManagerConfig{Connections: map[string]hashids.ConnectionConfig{
		"main": {Salt: testSalt, Alphabet: "abc"},
	}})
	if !errors.Is(err, hashids.ErrInvalidConfig) || !errors.Is(err, hashids.ErrAlphabetTooShort) {
		t.Errorf("bad alphabet err = %v", err)
	}
	if !strings.Contains(err.Error(), `"main"`) || strings.Contains(err.Error(), testSalt) {
		t.Errorf("error text = %v", err)
	}
}

func TestEmptyAlphabetMeansDefault(t *testing.T) {
	t.Parallel()

	m, err := hashids.NewManager(hashids.ManagerConfig{Connections: map[string]hashids.ConnectionConfig{"main": {Alphabet: ""}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.EncodeOne(1); got != "jR" {
		t.Errorf("EncodeOne(1) = %q", got)
	}
}

func TestConcurrentUse(t *testing.T) {
	t.Parallel()

	m := newManager(t)
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range 200 {
				v := uint64(i*1000 + n)
				if got, err := m.DecodeOne(m.EncodeOne(v)); err != nil || got != v {
					t.Errorf("round trip %d = %d, %v", v, got, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func FuzzRoundTrip(f *testing.F) {
	f.Add(uint64(0), uint64(1), "salt", 0)
	f.Add(uint64(18446744073709551615), uint64(42), "", 20)
	f.Fuzz(func(t *testing.T, a, b uint64, salt string, length int) {
		if length < 0 || length > 200 {
			return
		}
		h, err := hashids.New(salt, length, "")
		if err != nil {
			t.Skip()
		}
		id, err := h.Encode([]uint64{a, b})
		if err != nil {
			t.Fatal(err)
		}
		dec, err := h.Decode(id)
		if err != nil || !slices.Equal(dec, []uint64{a, b}) {
			t.Fatalf("%q -> %v, %v", id, dec, err)
		}
	})
}
