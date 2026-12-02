package mutlucell_test

import (
	"errors"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mutlucell"
)

func TestNormalizePhone(t *testing.T) {
	for _, in := range []string{
		"5321234567", "05321234567", "905321234567", "+905321234567", "00905321234567",
		"+90 532 123 45 67", "0 (532) 123-45-67", "0532.123.45.67", "  532 123 4567 ", "0532 123 45 67",
	} {
		got, err := mutlucell.NormalizePhone(in)
		if err != nil || got != "5321234567" {
			t.Errorf("NormalizePhone(%q) = %q, %v", in, got, err)
		}
	}
}

func TestNormalizePhoneRejects(t *testing.T) {
	for _, in := range []string{"", " - ", "2121234567", "532123456", "53212345678", "+4915112345678", "abc", "532+1234567"} {
		_, err := mutlucell.NormalizePhone(in)
		if !errors.Is(err, mutlucell.ErrInvalidPhone) {
			t.Errorf("NormalizePhone(%q) error = %v, want ErrInvalidPhone", in, err)
		}
	}
}

func TestPhoneNumberForms(t *testing.T) {
	p, err := mutlucell.ParsePhone("0532 123 45 67")
	if err != nil {
		t.Fatal(err)
	}
	if p.National() != "5321234567" || p.International() != "905321234567" || p.String() != "5321234567" {
		t.Errorf("unexpected forms: %s %s %s", p.National(), p.International(), p)
	}
}
