package barcode

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/boombuler/barcode/code128"
)

// GS1-128 is Code 128 that starts with FNC1 and carries GS1 Application
// Identifiers. The input is the usual human readable form,
// (01)09501101530003(17)140704(10)AB-123. Application Identifiers with a
// predefined length follow each other directly, the others are closed with
// FNC1 unless they are last. The library chooses the Code 128 character sets.

// gs1Element is one Application Identifier and its data.
type gs1Element struct{ ai, data string }

// gs1FixedLength returns the length of the data of the Application Identifiers
// that have a predefined length in the GS1 General Specifications (these never
// need an FNC1 after them), or 0 when the length is variable.
func gs1FixedLength(ai string) int {
	if len(ai) < 2 {
		return 0
	}
	two, _ := strconv.Atoi(ai[:2])

	three := 0
	if len(ai) >= 3 {
		three, _ = strconv.Atoi(ai[:3])
	}

	switch {
	case two == 0:
		return 18
	case two == 1 || two == 2:
		return 14
	case two >= 11 && two <= 13, two >= 15 && two <= 17:
		return 6
	case two == 20:
		return 2
	case two >= 31 && two <= 36 && len(ai) == 4:
		return 6
	case three >= 410 && three <= 417:
		return 13
	}

	return 0
}

// parseGS1 splits (AI)data(AI)data into elements.
func parseGS1(input string) ([]gs1Element, error) {
	runes := []rune(input)
	var elements []gs1Element

	for pos := 0; pos < len(runes); {
		if runes[pos] != '(' {
			return nil, charError(GS1128, runes[pos], pos)
		}
		pos++

		var ai strings.Builder
		for closed := false; !closed; pos++ {
			switch {
			case pos >= len(runes):
				return nil, dataError(GS1128, "an Application Identifier has no closing parenthesis")
			case runes[pos] == ')':
				closed = true
			case runes[pos] >= '0' && runes[pos] <= '9':
				ai.WriteRune(runes[pos])
			default:
				return nil, charError(GS1128, runes[pos], pos)
			}
		}

		if n := ai.Len(); n < 2 || n > 4 {
			return nil, dataError(GS1128, fmt.Sprintf("[%s] is not an Application Identifier, they have 2 to 4 digits", ai.String()))
		}

		var data strings.Builder
		for pos < len(runes) && runes[pos] != '(' {
			if runes[pos] < ' ' || runes[pos] > '~' || runes[pos] == ')' {
				return nil, charError(GS1128, runes[pos], pos)
			}
			data.WriteRune(runes[pos])
			pos++
		}
		if data.Len() == 0 {
			return nil, dataError(GS1128, fmt.Sprintf("the Application Identifier (%s) has no data", ai.String()))
		}

		elements = append(elements, gs1Element{ai.String(), data.String()})
	}

	if len(elements) == 0 {
		return nil, lengthError(GS1128, "at least one (AI)data pair is needed")
	}

	return elements, nil
}

// validate checks lengths, digits and check digits of the elements whose rules
// are known.
func (e gs1Element) validate() error {
	fixed := gs1FixedLength(e.ai)

	if fixed > 0 {
		for i, r := range []rune(e.data) {
			if r < '0' || r > '9' {
				return charError(GS1128, r, i)
			}
		}
		if len(e.data) != fixed {
			return lengthError(GS1128, fmt.Sprintf("(%s) needs %d digits, got %d", e.ai, fixed, len(e.data)))
		}
	}

	// GTIN, SSCC, contained GTIN and the location numbers end in a check digit.
	switch e.ai {
	case "00", "01", "02", "410", "411", "412", "413", "414", "415", "416", "417":
		body, last := e.data[:len(e.data)-1], e.data[len(e.data)-1]-'0'
		if expected := gs1CheckDigit(body); expected != last {
			return checksumError(GS1128, expected, last)
		}
	// Dates are YYMMDD, the day 00 means "no day".
	case "11", "12", "13", "15", "16", "17":
		month, _ := strconv.Atoi(e.data[2:4])
		day, _ := strconv.Atoi(e.data[4:6])
		if month < 1 || month > 12 || day > 31 {
			return dataError(GS1128, fmt.Sprintf("(%s) %s is not a YYMMDD date", e.ai, e.data))
		}
	}

	return nil
}

func encodeGS1128(data string) (*Encoded, error) {
	elements, err := parseGS1(data)
	if err != nil {
		return nil, err
	}

	var content, text strings.Builder
	content.WriteRune(code128.FNC1)
	for i, e := range elements {
		if err := e.validate(); err != nil {
			return nil, err
		}

		content.WriteString(e.ai + e.data)
		if gs1FixedLength(e.ai) == 0 && i+1 < len(elements) {
			content.WriteRune(code128.FNC1)
		}
		text.WriteString("(" + e.ai + ")" + e.data)
	}

	bc, err := code128.Encode(content.String())
	if err != nil {
		return nil, libraryError(GS1128, err)
	}

	return oneD(GS1128, bc, text.String()), nil
}
