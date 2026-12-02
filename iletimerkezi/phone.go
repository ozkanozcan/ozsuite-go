package iletimerkezi

import (
	"fmt"
	"strings"
)

// PhoneNumber is a validated Turkish mobile number: ten digits starting with 5.
type PhoneNumber struct {
	national string
}

// ParsePhone normalizes 0532 123 45 67, +90 532 123 45 67, 0090532..., 90532...
// and 532.... Spaces, dashes, dots and parentheses are ignored. A blank input
// or a number that is not a Turkish mobile number returns an error wrapping
// ErrInvalidPhone.
func ParsePhone(input string) (PhoneNumber, error) {
	trimmed := strings.TrimSpace(input)
	digits := make([]byte, 0, len(trimmed))

	for i, r := range trimmed {
		switch {
		case r >= '0' && r <= '9':
			digits = append(digits, byte(r))
		case r == '+' && i == 0:
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')' || r == '\u00a0':
		default:
			return PhoneNumber{}, fmt.Errorf("%w: %q", ErrInvalidPhone, trimmed)
		}
	}

	if len(digits) == 0 {
		return PhoneNumber{}, fmt.Errorf("%w: the number is empty", ErrInvalidPhone)
	}

	national := string(digits)
	switch {
	case strings.HasPrefix(national, "0090"):
		national = national[4:]
	case strings.HasPrefix(national, "90"):
		national = national[2:]
	case strings.HasPrefix(national, "0"):
		national = national[1:]
	}

	if len(national) != 10 || national[0] != '5' {
		return PhoneNumber{}, fmt.Errorf("%w: %q (use 0532..., +90532..., 90532... or 532...)", ErrInvalidPhone, trimmed)
	}

	return PhoneNumber{national: national}, nil
}

// NormalizePhone returns the international 905XXXXXXXXX form of a Turkish
// mobile number, the form the client sends to İleti Merkezi.
func NormalizePhone(input string) (string, error) {
	number, err := ParsePhone(input)
	if err != nil {
		return "", err
	}

	return number.International(), nil
}

// National returns 5XXXXXXXXX.
func (p PhoneNumber) National() string { return p.national }

// International returns 905XXXXXXXXX.
func (p PhoneNumber) International() string { return "90" + p.national }

// String returns the international form.
func (p PhoneNumber) String() string { return p.International() }
