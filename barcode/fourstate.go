package barcode

import (
	"fmt"
	"math/big"
	"math/bits"
	"strings"
	"sync"
)

// Postal codes made of bars of different heights: POSTNET and PLANET (two
// heights), the Royal Mail 4-State Customer Code and KIX (four states), the
// USPS Intelligent Mail barcode (four states, 65 bars) and the two-track
// Pharmacode.
//
// Sources: the USPS-B-3200 specification for the Intelligent Mail barcode, the
// USPS POSTNET and PLANET definitions, the Royal Mail 4-State Customer Code
// specification and the Laetus Pharmacode guide.

// postnetBars are the bars of the digits 0 to 9 (1 tall, 0 short). PLANET uses
// the inverse.
var postnetBars = [10][5]uint8{
	{1, 1, 0, 0, 0}, {0, 0, 0, 1, 1}, {0, 0, 1, 0, 1}, {0, 0, 1, 1, 0}, {0, 1, 0, 0, 1},
	{0, 1, 0, 1, 0}, {0, 1, 1, 0, 0}, {1, 0, 0, 0, 1}, {1, 0, 0, 1, 0}, {1, 0, 1, 0, 0},
}

// encodePostal encodes POSTNET and PLANET: a frame bar, the digits, a check
// digit that makes the digit sum a multiple of 10 and a closing frame bar. The
// check digit is always added.
func encodePostal(t Type, data string) (*Encoded, error) {
	digits, err := digitValues(t, data)
	if err != nil {
		return nil, err
	}

	sum := 0
	for _, d := range digits {
		sum += d
	}
	digits = append(digits, (10-sum%10)%10)

	planet := t == Planet
	bars := []span{spanFull}
	for _, d := range digits {
		for _, tall := range postnetBars[d] {
			if (tall == 1) != planet {
				bars = append(bars, spanFull)
			} else {
				bars = append(bars, spanShort)
			}
		}
	}
	bars = append(bars, spanFull)

	return fourState(t, bars, digitText(digits)), nil
}

const royalMailChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// royalMailHalves are the two halves of the four bars of a Royal Mail
// character, as 0011 style patterns ordered by their value 1 to 6.
var royalMailHalves = [6]uint8{0b0011, 0b0101, 0b0110, 0b1001, 0b1010, 0b1100}

// royalMailBars returns the bars of the character at index in the 6 by 6 grid:
// the row picks the top halves, the column the bottom halves. A bar is full
// when both halves are long, an ascender when only the top is, a descender
// when only the bottom is and a tracker when neither is.
func royalMailBars(index int) [4]span {
	top, bottom := royalMailHalves[index/6], royalMailHalves[index%6]

	var bars [4]span
	for bar := range bars {
		shift := 3 - bar
		switch t, b := top>>shift&1, bottom>>shift&1; {
		case t == 1 && b == 1:
			bars[bar] = spanFull
		case t == 1:
			bars[bar] = spanAscender
		case b == 1:
			bars[bar] = spanDescender
		default:
			bars[bar] = spanTracker
		}
	}

	return bars
}

func encodeRoyalMail(t Type, data string) (*Encoded, error) {
	upper := upperASCII(data)

	var indexes []int
	for i, r := range []rune(upper) {
		index := strings.IndexRune(royalMailChars, r)
		if index < 0 {
			return nil, charError(t, r, i)
		}
		indexes = append(indexes, index)
	}

	text := upper
	var bars []span
	if t == RMS4CC {
		check := royalMailCheck(indexes)
		indexes = append(indexes, check)
		text += string(royalMailChars[check])
		bars = append(bars, spanAscender)
	}

	for _, index := range indexes {
		b := royalMailBars(index)
		bars = append(bars, b[:]...)
	}

	if t == RMS4CC {
		bars = append(bars, spanFull)
	}

	return fourState(t, bars, text), nil
}

// royalMailCheck is the check character: the top and bottom values (1 to 6) of
// all characters are summed separately modulo 6 and the pair names the
// character in the grid.
func royalMailCheck(indexes []int) int {
	top, bottom := 0, 0
	for _, index := range indexes {
		top += index/6 + 1
		bottom += index%6 + 1
	}

	// A sum of 0 modulo 6 is the value 6, the last row or column.
	return (top+5)%6*6 + (bottom+5)%6
}

// encodePharmacode2Track encodes the two-track Pharmacode in bijective base 3:
// 1 is a lower bar, 2 an upper bar and 3 a full bar.
func encodePharmacode2Track(data string) (*Encoded, error) {
	value, err := pharmaValue(Pharmacode2Track, data, 4, 64570080, "an integer from 4 to 64570080")
	if err != nil {
		return nil, err
	}

	var bars []span
	for rest := value; rest > 0; {
		switch rest % 3 {
		case 0:
			bars = append(bars, spanFull)
			rest = (rest - 3) / 3
		case 1:
			bars = append(bars, spanLower)
			rest = (rest - 1) / 3
		default:
			bars = append(bars, spanUpper)
			rest = (rest - 2) / 3
		}
	}

	// Least significant digit first: the code reads the other way.
	for i, j := 0, len(bars)-1; i < j; i, j = i+1, j-1 {
		bars[i], bars[j] = bars[j], bars[i]
	}

	return fourState(Pharmacode2Track, bars, fmt.Sprint(value)), nil
}

// ---- Intelligent Mail barcode ----

// imbBarMap is USPS-B-3200 Appendix D Table IV: the position (1 to 130) of
// each of the 13 bits of the ten characters in the 65 descender and 65
// ascender slots.
var imbBarMap = [130]uint8{
	67, 6, 78, 16, 86, 95, 34, 40, 45, 113, 117, 121, 62, 87, 18, 104, 41, 76, 57, 119, 115, 72, 97, 2, 127, 26, 105,
	35, 122, 52, 114, 7, 24, 82, 68, 63, 94, 44, 77, 112, 70, 100, 39, 30, 107, 15, 125, 85, 10, 65, 54, 88, 20, 106,
	46, 66, 8, 116, 29, 61, 99, 80, 90, 37, 123, 51, 25, 84, 129, 56, 4, 109, 96, 28, 36, 47, 11, 71, 33, 102, 21, 9,
	17, 49, 124, 79, 64, 91, 42, 69, 53, 60, 14, 1, 27, 103, 126, 75, 89, 50, 120, 19, 32, 110, 92, 111, 130, 59, 31,
	12, 81, 43, 55, 5, 74, 22, 101, 128, 58, 118, 48, 108, 38, 98, 93, 23, 83, 13, 73, 3,
}

// imbNof13 returns the 13 bit words with exactly ones bits set, in the order of
// USPS-B-3200 Appendix D: pairs of a word and its bit reversal first,
// palindromes filled in from the end.
func imbNof13(ones, size int) []uint16 {
	table := make([]uint16, size)
	low, high := 0, size-1

	for word := range uint16(8192) {
		if bits.OnesCount16(word) != ones {
			continue
		}

		reversed := bits.Reverse16(word) >> 3
		switch {
		case reversed < word:
			continue
		case reversed == word:
			table[high] = word
			high = max(high-1, 0)
		default:
			table[low], table[low+1] = word, reversed
			low += 2
		}
	}

	return table
}

var imbTables = sync.OnceValues(func() ([]uint16, []uint16) {
	return imbNof13(5, 1287), imbNof13(2, 78)
})

// imbCRC11 is the 11 bit frame check sequence over the low 102 bits of the
// number (CRC-11, polynomial 0x0F35, initial value 0x7FF).
func imbCRC11(b [13]byte) uint16 {
	const polynomial = 0x0F35

	fcs := uint16(0x07FF)
	step := func(data uint16) {
		if (fcs^data)&0x400 != 0 {
			fcs = (fcs << 1) ^ polynomial
		} else {
			fcs <<= 1
		}
		fcs &= 0x7FF
	}

	// The first byte only holds 6 bits.
	data := uint16(b[0]) << 5
	for range 6 {
		step(data)
		data <<= 1
	}

	for _, v := range b[1:] {
		data := uint16(v) << 3
		for range 8 {
			step(data)
			data <<= 1
		}
	}

	return fcs
}

// imbLetters returns the bar letters (A ascender, D descender, F full, T
// tracker) for a 20 digit tracking code and a routing code of 0, 5, 9 or 11
// digits.
func imbLetters(tracking, routing []int) string {
	// Step 1: one big number. The routing code comes first, with an offset that
	// tells the lengths apart, then the tracking code (the second digit has
	// base 5).
	value := new(big.Int)
	ten, five := big.NewInt(10), big.NewInt(5)
	for _, d := range routing {
		value.Mul(value, ten).Add(value, big.NewInt(int64(d)))
	}
	switch len(routing) {
	case 5:
		value.Add(value, big.NewInt(1))
	case 9:
		value.Add(value, big.NewInt(100_001))
	case 11:
		value.Add(value, big.NewInt(1_000_100_001))
	}
	value.Mul(value, ten).Add(value, big.NewInt(int64(tracking[0])))
	value.Mul(value, five).Add(value, big.NewInt(int64(tracking[1])))
	for _, d := range tracking[2:] {
		value.Mul(value, ten).Add(value, big.NewInt(int64(d)))
	}

	// Step 2: the frame check sequence over 102 bits.
	mask := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 102), big.NewInt(1))
	var buf [16]byte
	new(big.Int).And(value, mask).FillBytes(buf[:])
	fcs := imbCRC11([13]byte(buf[3:]))

	// Step 3: ten codewords. The last has base 636, the others base 1365.
	var codewords [10]int
	rest, mod := new(big.Int).Set(value), new(big.Int)
	rest.DivMod(rest, big.NewInt(636), mod)
	codewords[9] = int(mod.Int64())
	for i := 8; i >= 1; i-- {
		rest.DivMod(rest, big.NewInt(1365), mod)
		codewords[i] = int(mod.Int64())
	}
	codewords[0] = int(rest.Int64())

	// Step 4: hide the FCS in the codewords.
	codewords[9] *= 2
	if fcs >= 1024 {
		codewords[0] += 659
	}

	// Step 5: codewords to 13 bit characters, inverted where the FCS bit is set.
	five13, two13 := imbTables()
	var characters [10]uint16
	for i, cw := range codewords {
		var c uint16
		if cw < 1287 {
			c = five13[cw]
		} else {
			c = two13[cw-1287]
		}
		if fcs&(1<<i) != 0 {
			c = 0x1FFF - c
		}
		characters[i] = c
	}

	// Step 6: spread the bits over the 65 bars.
	var slots [130]uint8
	for i, c := range characters {
		for bit := range 13 {
			slots[imbBarMap[13*i+bit]-1] = uint8(c >> bit & 1)
		}
	}

	letters := make([]byte, 65)
	for bar := range letters {
		switch asc, desc := slots[bar+65], slots[bar]; {
		case asc == 1 && desc == 1:
			letters[bar] = 'F'
		case asc == 1:
			letters[bar] = 'A'
		case desc == 1:
			letters[bar] = 'D'
		default:
			letters[bar] = 'T'
		}
	}

	return string(letters)
}

func encodeIMB(data string) (*Encoded, error) {
	seenDash := false
	for i, r := range []rune(data) {
		if r == '-' && !seenDash {
			seenDash = true
			continue
		}
		if r < '0' || r > '9' {
			return nil, charError(IMB, r, i)
		}
	}

	trackingText, routingText, _ := strings.Cut(data, "-")
	tracking, _ := digitValues(IMB, trackingText)
	routing, _ := digitValues(IMB, routingText)

	if len(tracking) != 20 {
		return nil, lengthError(IMB, fmt.Sprintf("the tracking code has %d digits, expected 20", len(tracking)))
	}
	if tracking[1] > 4 {
		return nil, charError(IMB, rune('0'+tracking[1]), 1)
	}
	switch len(routing) {
	case 0, 5, 9, 11:
	default:
		return nil, lengthError(IMB, fmt.Sprintf("the routing code has %d digits, expected 0, 5, 9 or 11", len(routing)))
	}

	letters := imbLetters(tracking, routing)
	bars := make([]span, len(letters))
	for i, l := range []byte(letters) {
		switch l {
		case 'F':
			bars[i] = spanFull
		case 'A':
			bars[i] = spanAscender
		case 'D':
			bars[i] = spanDescender
		default:
			bars[i] = spanTracker
		}
	}

	return fourState(IMB, bars, ""), nil
}
