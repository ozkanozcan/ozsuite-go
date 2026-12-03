package paypal

import (
	"math/big"
	"regexp"
	"strings"
)

// ZeroDecimalCurrencies are the currencies PayPal takes without decimals.
var ZeroDecimalCurrencies = []string{"HUF", "JPY", "TWD"}

var decimalPattern = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)$`)

// Decimals returns how many decimals PayPal takes for a currency (0 for JPY, HUF and TWD, else 2).
func Decimals(currency string) int {
	currency = strings.ToUpper(currency)
	for _, zero := range ZeroDecimalCurrencies {
		if zero == currency {
			return 0
		}
	}

	return 2
}

// parseDecimal parses a plain decimal string such as "10.5". Floats, exponents and fractions are refused.
func parseDecimal(value string) (*big.Rat, error) {
	value = strings.TrimSpace(value)
	if !decimalPattern.MatchString(value) {
		return nil, invalidf("'%s' is not a valid decimal amount.", value)
	}
	rat, ok := new(big.Rat).SetString(value)
	if !ok {
		return nil, invalidf("'%s' is not a valid decimal amount.", value)
	}

	return rat, nil
}

// formatRat renders a rational with exactly decimals digits, rounding half away from zero.
func formatRat(value *big.Rat, decimals int) string {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	num := new(big.Int).Mul(new(big.Int).Abs(value.Num()), scale)
	den := value.Denom()
	// floor((2*num + den) / (2*den)) rounds half up on the absolute value.
	num.Mul(num, big.NewInt(2))
	num.Add(num, den)
	num.Quo(num, new(big.Int).Mul(den, big.NewInt(2)))

	digits := num.String()
	if len(digits) <= decimals {
		digits = strings.Repeat("0", decimals-len(digits)+1) + digits
	}
	out := digits
	if decimals > 0 {
		out = digits[:len(digits)-decimals] + "." + digits[len(digits)-decimals:]
	}
	if value.Sign() < 0 && num.Sign() != 0 {
		out = "-" + out
	}

	return out
}

// FormatAmount formats a decimal string for a currency: two decimals, none for JPY, HUF and TWD,
// rounded half away from zero. Amounts are decimal strings, never floats.
func FormatAmount(value, currency string) (string, error) {
	rat, err := parseDecimal(value)
	if err != nil {
		return "", err
	}

	return formatRat(rat, Decimals(currency)), nil
}

// FormatMinor formats an amount in minor units (cents) for a currency: 1999 EUR cents is "19.99".
func FormatMinor(minor int64, currency string) string {
	return formatRat(new(big.Rat).SetFrac(big.NewInt(minor), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(Decimals(currency))), nil)), Decimals(currency))
}

// FormatPercentage formats a tax percentage: up to six decimals, at least two, such as "8.875" or "19.00".
func FormatPercentage(value string) (string, error) {
	rat, err := parseDecimal(value)
	if err != nil {
		return "", err
	}

	return percentage(rat), nil
}

func percentage(rat *big.Rat) string {
	out := formatRat(rat, 6)
	dot := strings.IndexByte(out, '.')
	end := len(out)
	for end > dot+3 && out[end-1] == '0' {
		end--
	}

	return out[:end]
}

// Money is a PayPal money object: a currency code and a decimal string value.
type Money struct {
	CurrencyCode string `json:"currency_code"`
	Value        string `json:"value"`
}

// NewMoney formats a decimal string for the currency.
func NewMoney(value, currency string) (Money, error) {
	currency = strings.ToUpper(currency)
	formatted, err := FormatAmount(value, currency)
	if err != nil {
		return Money{}, err
	}

	return Money{CurrencyCode: currency, Value: formatted}, nil
}

// MoneyFromMinor builds money from minor units: MoneyFromMinor(1999, "EUR") is 19.99 EUR.
func MoneyFromMinor(minor int64, currency string) Money {
	currency = strings.ToUpper(currency)

	return Money{CurrencyCode: currency, Value: FormatMinor(minor, currency)}
}

// Rat returns the value as an exact rational number.
func (m Money) Rat() (*big.Rat, error) {
	rat, err := parseDecimal(m.Value)
	if err != nil {
		return nil, decodeErrorf("'%s' is not a decimal", m.Value)
	}

	return rat, nil
}

// String implements fmt.Stringer: "19.99 USD".
func (m Money) String() string { return m.Value + " " + m.CurrencyCode }
