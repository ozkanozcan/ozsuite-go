package barcode

import (
	"fmt"
	"strconv"
	"strings"
)

// The symbologies of this file are drawn from tables written from the public
// specifications: ISO/IEC 15420 (UPC/EAN), the MSI Plessey and Code 11
// definitions and the Laetus Pharmacode guide.

// UPC/EAN number set A (the L code) and B (the G code), digits 0 to 9.
var (
	setA = [10]string{"0001101", "0011001", "0010011", "0111101", "0100011", "0110001", "0101111", "0111011", "0110111", "0001011"}
	setB = [10]string{"0100111", "0110011", "0011011", "0100001", "0011101", "0111001", "0000101", "0010001", "0001001", "0010111"}
)

// bitsOf turns a string of 0 and 1 into modules.
func bitsOf(pattern string) []bool {
	modules := make([]bool, len(pattern))
	for i := range len(pattern) {
		modules[i] = pattern[i] == '1'
	}

	return modules
}

// widthsOf turns alternating bar and space widths into modules, starting with
// a bar.
func widthsOf(widths []int) []bool {
	var modules []bool
	for i, w := range widths {
		for range w {
			modules = append(modules, i%2 == 0)
		}
	}

	return modules
}

// numberSet returns the module pattern of a digit in set A or B.
func numberSet(choice byte, digit int) string {
	if choice == 'A' {
		return setA[digit]
	}

	return setB[digit]
}

// digitValues reads digits-only data into numbers.
func digitValues(t Type, data string) ([]int, error) {
	if err := digitsOnly(t, data); err != nil {
		return nil, err
	}

	values := make([]int, len(data))
	for i := range len(data) {
		values[i] = int(data[i] - '0')
	}

	return values, nil
}

func digitText(values []int) string {
	var b strings.Builder
	for _, v := range values {
		b.WriteByte(byte('0' + v))
	}

	return b.String()
}

// ---- EAN-2 and EAN-5 ----

// ean5Parity is the parity of the five digits of an EAN-5, selected by the
// check value.
var ean5Parity = [10]string{"BBAAA", "BABAA", "BAABA", "BAAAB", "ABBAA", "AABBA", "AAABB", "ABABA", "ABAAB", "AABAB"}

func encodeSupplement(t Type, data string) (*Encoded, error) {
	want := 2
	if t == EAN5 {
		want = 5
	}

	digits, err := digitValues(t, data)
	if err != nil {
		return nil, err
	}
	if len(digits) != want {
		return nil, lengthError(t, fmt.Sprintf("the data has %d digits, expected %d", len(digits), want))
	}

	var parity string
	if want == 2 {
		parity = [4]string{"AA", "AB", "BA", "BB"}[(digits[0]*10+digits[1])%4]
	} else {
		parity = ean5Parity[ean5Check(digits)]
	}

	// Start 1011, then the digits separated by 01.
	modules := bitsOf("1011")
	for i, d := range digits {
		if i > 0 {
			modules = append(modules, bitsOf("01")...)
		}
		modules = append(modules, bitsOf(numberSet(parity[i], d))...)
	}

	return linear(t, modules, digitText(digits)), nil
}

// ean5Check is the value that selects the parity pattern of an EAN-5:
// 3 * (d1 + d3 + d5) + 9 * (d2 + d4) modulo 10.
func ean5Check(d []int) int {
	return (3*(d[0]+d[2]+d[4]) + 9*(d[1]+d[3])) % 10
}

// ---- UPC-E ----

// upcEParity is the parity of the six digits for number system 0, selected by
// the check digit. Number system 1 uses the inverse.
var upcEParity = [10]string{"BBBAAA", "BBABAA", "BBAABA", "BBAAAB", "BABBAA", "BAABBA", "BAAABB", "BABABA", "BABAAB", "BAABAB"}

func encodeUPCE(data string) (*Encoded, error) {
	digits, err := digitValues(UPCE, data)
	if err != nil {
		return nil, err
	}

	var (
		system, given int
		six           []int
		hasCheck      bool
	)
	switch n := len(digits); n {
	case 6:
		six = digits
	case 7:
		system, six = digits[0], digits[1:]
	case 8:
		system, six, given, hasCheck = digits[0], digits[1:7], digits[7], true
	case 11, 12:
		system = digits[0]
		if six = compressUPCA(digits[:11]); six == nil {
			return nil, dataError(UPCE, "this UPC-A number cannot be written as UPC-E (the zeros are not where UPC-E needs them)")
		}
		if n == 12 {
			given, hasCheck = digits[11], true
		}
	default:
		return nil, lengthError(UPCE, fmt.Sprintf("the data has %d digits, expected 6, 7 or 8, or the 11 or 12 digits of a UPC-A", n))
	}

	if system > 1 {
		return nil, charError(UPCE, rune('0'+system), 0)
	}

	upcA := append([]int{system}, expandUPCE(six)...)
	check := int(gs1CheckDigit(digitText(upcA)))
	if hasCheck && given != check {
		return nil, checksumError(UPCE, byte(check), byte(given))
	}

	parity := upcEParity[check]
	modules := bitsOf("101")
	for i, d := range six {
		// Number system 1 flips every choice.
		choice := byte('B')
		if (parity[i] == 'A') == (system == 0) {
			choice = 'A'
		}
		modules = append(modules, bitsOf(numberSet(choice, d))...)
	}
	modules = append(modules, bitsOf("010101")...)

	text := digitText(append(append([]int{system}, six...), check))

	return linear(UPCE, modules, text), nil
}

// expandUPCE returns the ten digits of a UPC-A (after the number system) that
// a UPC-E stands for.
func expandUPCE(six []int) []int {
	a, b, c, d, e, f := six[0], six[1], six[2], six[3], six[4], six[5]

	switch {
	case f <= 2:
		return []int{a, b, f, 0, 0, 0, 0, c, d, e}
	case f == 3:
		return []int{a, b, c, 0, 0, 0, 0, 0, d, e}
	case f == 4:
		return []int{a, b, c, d, 0, 0, 0, 0, 0, e}
	}

	return []int{a, b, c, d, e, 0, 0, 0, 0, f}
}

func allZero(d []int) bool {
	for _, v := range d {
		if v != 0 {
			return false
		}
	}

	return true
}

// compressUPCA returns the six digits of the UPC-E for the first 11 digits of
// a UPC-A, or nil when its zeros do not allow it.
func compressUPCA(upcA []int) []int {
	m, p := upcA[1:6], upcA[6:11]

	switch {
	case m[2] <= 2 && allZero(m[3:]) && allZero(p[:2]):
		return []int{m[0], m[1], p[2], p[3], p[4], m[2]}
	case allZero(m[3:]) && allZero(p[:3]):
		return []int{m[0], m[1], m[2], p[3], p[4], 3}
	case m[4] == 0 && allZero(p[:4]):
		return []int{m[0], m[1], m[2], m[3], p[4], 4}
	case allZero(p[:4]) && p[4] >= 5:
		return []int{m[0], m[1], m[2], m[3], m[4], p[4]}
	}

	return nil
}

// ---- MSI Plessey ----

func encodeMSI(t Type, data string) (*Encoded, error) {
	digits, err := digitValues(t, data)
	if err != nil {
		return nil, err
	}
	if len(digits) == 0 {
		return nil, lengthError(t, "the data is empty")
	}

	if t == MSIChecksum {
		// A check value of 10 is written as the two digits 1 and 0.
		if check := msiCheck(digits); check == 10 {
			digits = append(digits, 1, 0)
		} else {
			digits = append(digits, check)
		}
	}

	// Start 110, every digit as four bits (1 is 110, 0 is 100), stop 1001.
	modules := bitsOf("110")
	for _, d := range digits {
		for shift := 3; shift >= 0; shift-- {
			if d>>shift&1 == 1 {
				modules = append(modules, bitsOf("110")...)
			} else {
				modules = append(modules, bitsOf("100")...)
			}
		}
	}
	modules = append(modules, bitsOf("1001")...)

	return linear(t, modules, digitText(digits)), nil
}

// msiCheck is the IBM modulo 11 check: weights 2 to 7 from the right,
// (11 - sum % 11) % 11.
func msiCheck(digits []int) int {
	sum := 0
	for i := range digits {
		sum += digits[len(digits)-1-i] * (2 + i%6)
	}

	return (11 - sum%11) % 11
}

// ---- Code 11 ----

// code11Widths are the element widths (bar, space, bar, space, bar) of 0 to 9
// and "-", then the start and stop character.
var code11Widths = [12][5]int{
	{1, 1, 1, 1, 2}, {2, 1, 1, 1, 2}, {1, 2, 1, 1, 2}, {2, 2, 1, 1, 1},
	{1, 1, 2, 1, 2}, {2, 1, 2, 1, 1}, {1, 2, 2, 1, 1}, {1, 1, 1, 2, 2},
	{2, 1, 1, 2, 1}, {2, 1, 1, 1, 1}, {1, 1, 2, 1, 1}, {1, 1, 2, 2, 1},
}

func encodeCode11(data string) (*Encoded, error) {
	// Values: digits are themselves, "-" is 10.
	var values []int
	for i, r := range []rune(data) {
		switch {
		case r >= '0' && r <= '9':
			values = append(values, int(r-'0'))
		case r == '-':
			values = append(values, 10)
		default:
			return nil, charError(Code11, r, i)
		}
	}

	dataLen := len(values)
	values = append(values, code11Check(values, 10))
	// The K check only from 10 data characters.
	if dataLen >= 10 {
		values = append(values, code11Check(values, 9))
	}

	var modules []bool
	add := func(index int, gap bool) {
		modules = append(modules, widthsOf(code11Widths[index][:])...)
		if gap {
			modules = append(modules, false)
		}
	}

	add(11, true)
	for _, v := range values {
		add(v, true)
	}
	add(11, false)

	var text strings.Builder
	for _, v := range values {
		if v == 10 {
			text.WriteByte('-')
		} else {
			text.WriteByte(byte('0' + v))
		}
	}

	return linear(Code11, modules, text.String()), nil
}

// code11Check is the Code 11 check value: weights 1, 2, ... from the right,
// wrapping after wrap, modulo 11.
func code11Check(values []int, wrap int) int {
	weight, sum := 1, 0
	for i := len(values) - 1; i >= 0; i-- {
		sum += weight * values[i]
		if weight == wrap {
			weight = 1
		} else {
			weight++
		}
	}

	return sum % 11
}

// ---- Pharmacode ----

func encodePharmacode(data string) (*Encoded, error) {
	value, err := pharmaValue(Pharmacode, data, 3, 131070, "an integer from 3 to 131070")
	if err != nil {
		return nil, err
	}

	// Read right to left: even is a wide bar, odd a narrow one.
	var bars []int
	for rest := value; rest > 0; {
		if rest%2 == 0 {
			bars = append(bars, 3)
			rest = (rest - 2) / 2
		} else {
			bars = append(bars, 1)
			rest = (rest - 1) / 2
		}
	}

	var modules []bool
	for i := len(bars) - 1; i >= 0; i-- {
		if i < len(bars)-1 {
			modules = append(modules, false, false)
		}
		for range bars[i] {
			modules = append(modules, true)
		}
	}

	return linear(Pharmacode, modules, strconv.Itoa(value)), nil
}

// pharmaValue reads the integer of a Pharmacode and checks its range.
func pharmaValue(t Type, data string, lo, hi int, expected string) (int, error) {
	digits, err := digitValues(t, data)
	if err != nil {
		return 0, err
	}
	if len(digits) == 0 || len(digits) > 9 {
		return 0, lengthError(t, fmt.Sprintf("the data has %d digits, expected %s", len(digits), expected))
	}

	value := 0
	for _, d := range digits {
		value = value*10 + d
	}
	if value < lo || value > hi {
		return 0, dataError(t, fmt.Sprintf("the value %d is out of range, expected %s", value, expected))
	}

	return value, nil
}
