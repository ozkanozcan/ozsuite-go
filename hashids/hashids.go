package hashids

import (
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

// DefaultAlphabet is the default alphabet of PHP's Hashids\Hashids.
const DefaultAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890"

const (
	seps     = "cfhistuCFHISTU"
	guardDiv = 12
	minAlpha = 16
	hexChunk = 12
)

// Hashids encodes and decodes numbers for one salt, minimum length and
// alphabet. Create it with [New]. It is immutable and safe for concurrent use.
type Hashids struct {
	salt      []rune
	minLength int
	alphabet  []rune
	seps      []rune
	guards    []rune
}

// New builds an encoder. New("", 0, DefaultAlphabet) equals PHP's new
// Hashids(). An empty alphabet means [DefaultAlphabet]. The salt is key
// material and is never part of an error message or of the String output.
//
// The error wraps [ErrInvalidConfig] and one of [ErrAlphabetTooShort],
// [ErrAlphabetHasSpace] or [ErrNegativeLength].
func New(salt string, minLength int, alphabet string) (*Hashids, error) {
	if minLength < 0 {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, ErrNegativeLength)
	}
	if alphabet == "" {
		alphabet = DefaultAlphabet
	}

	var unique []rune
	for _, c := range alphabet {
		if !slices.Contains(unique, c) {
			unique = append(unique, c)
		}
	}
	if len(unique) < minAlpha {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, ErrAlphabetTooShort)
	}
	if slices.Contains(unique, ' ') {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, ErrAlphabetHasSpace)
	}

	saltRunes := []rune(salt)
	separators := []rune(seps)

	var sepList, alpha []rune
	for _, c := range separators {
		if slices.Contains(unique, c) {
			sepList = append(sepList, c)
		}
	}
	for _, c := range unique {
		if !slices.Contains(separators, c) {
			alpha = append(alpha, c)
		}
	}
	sepList = shuffle(sepList, saltRunes)

	// PHP: !$seps || strlen($alphabet) / strlen($seps) > 3.5, without floats.
	if len(sepList) == 0 || len(alpha)*2 > len(sepList)*7 {
		wanted := (len(alpha)*2 + 6) / 7
		if wanted > len(sepList) {
			n := min(wanted-len(sepList), len(alpha))
			sepList = append(sepList, alpha[:n]...)
			alpha = alpha[n:]
		}
	}

	alpha = shuffle(alpha, saltRunes)
	guardCount := (len(alpha) + guardDiv - 1) / guardDiv

	var guards []rune
	if len(alpha) < 3 {
		n := min(guardCount, len(sepList))
		guards = slices.Clone(sepList[:n])
		sepList = sepList[n:]
	} else {
		n := min(guardCount, len(alpha))
		guards = slices.Clone(alpha[:n])
		alpha = alpha[n:]
	}

	return &Hashids{
		salt:      saltRunes,
		minLength: minLength,
		alphabet:  slices.Clone(alpha),
		seps:      slices.Clone(sepList),
		guards:    guards,
	}, nil
}

// String describes the encoder without its salt or alphabet.
func (h *Hashids) String() string {
	return "hashids.Hashids{minLength: " + strconv.Itoa(h.minLength) + "}"
}

// GoString is like [Hashids.String], so %#v never prints key material.
func (h *Hashids) GoString() string { return h.String() }

// MinLength returns the minimum id length.
func (h *Hashids) MinLength() int { return h.minLength }

// Encode encodes numbers into one id. It returns [ErrNoNumbers] for an empty
// slice.
func (h *Hashids) Encode(numbers []uint64) (string, error) {
	if len(numbers) == 0 {
		return "", ErrNoNumbers
	}

	return h.encode(numbers), nil
}

// EncodeOne encodes a single number, the usual primary key case. It cannot fail.
func (h *Hashids) EncodeOne(number uint64) string {
	return h.encode([]uint64{number})
}

func (h *Hashids) encode(numbers []uint64) string {
	alphabet := slices.Clone(h.alphabet)

	var numbersHash uint64
	for i, n := range numbers {
		numbersHash += n % uint64(100+i)
	}

	lottery := pick(alphabet, numbersHash)
	ret := []rune{lottery}

	for i, n := range numbers {
		buffer := make([]rune, 0, len(alphabet)+1+len(h.salt))
		buffer = append(buffer, lottery)
		buffer = append(buffer, h.salt...)
		buffer = append(buffer, alphabet...)
		buffer = buffer[:len(alphabet)]
		alphabet = shuffle(alphabet, buffer)

		hashed := hash(n, alphabet)
		ret = append(ret, hashed...)

		if i+1 < len(numbers) {
			first := hashed[0]
			remainder := n % (uint64(first) + uint64(i))
			ret = append(ret, pick(h.seps, remainder))
		}
	}

	if len(ret) < h.minLength && len(h.guards) > 0 {
		ret = slices.Insert(ret, 0, pick(h.guards, numbersHash+uint64(ret[0])))

		if len(ret) < h.minLength {
			ret = append(ret, pick(h.guards, numbersHash+uint64(ret[2])))
		}
	}

	half := len(alphabet) / 2
	for len(ret) < h.minLength {
		alphabet = shuffle(alphabet, alphabet)
		padded := make([]rune, 0, len(alphabet)+len(ret))
		padded = append(padded, alphabet[half:]...)
		padded = append(padded, ret...)
		padded = append(padded, alphabet[:half]...)
		ret = padded

		if excess := len(ret) - h.minLength; excess > 0 {
			start := excess / 2
			ret = ret[start : start+h.minLength]
		}
	}

	return string(ret)
}

// Decode decodes an id into its numbers. It returns [ErrInvalidID] for
// anything this instance could not have produced (wrong salt, foreign
// characters, tampering, numbers beyond uint64). Every decoded id is
// re-encoded and compared, so only the canonical spelling is accepted.
func (h *Hashids) Decode(id string) ([]uint64, error) {
	// PHP trim() strips these characters.
	trimmed := strings.Trim(id, " \t\n\r\x00\x0B")
	if trimmed == "" {
		return nil, ErrInvalidID
	}

	parts := splitRunes([]rune(trimmed), func(c rune) bool { return slices.Contains(h.guards, c) || c == ' ' })
	index := 0
	if len(parts) == 2 || len(parts) == 3 {
		index = 1
	}
	if index >= len(parts) || len(parts[index]) == 0 {
		return nil, ErrInvalidID
	}

	breakdown := parts[index]
	lottery, rest := breakdown[0], breakdown[1:]
	alphabet := slices.Clone(h.alphabet)

	var numbers []uint64
	for _, part := range splitRunes(rest, func(c rune) bool { return slices.Contains(h.seps, c) || c == ' ' }) {
		buffer := make([]rune, 0, len(alphabet)+1+len(h.salt))
		buffer = append(buffer, lottery)
		buffer = append(buffer, h.salt...)
		buffer = append(buffer, alphabet...)
		buffer = buffer[:len(alphabet)]
		alphabet = shuffle(alphabet, buffer)

		n, ok := unhash(part, alphabet)
		if !ok {
			return nil, ErrInvalidID
		}
		numbers = append(numbers, n)
	}

	if h.encode(numbers) != trimmed {
		return nil, ErrInvalidID
	}

	return numbers, nil
}

// DecodeOne decodes an id that holds exactly one number. It returns
// [ErrInvalidID] for an invalid id and [ErrNotSingle] when the id holds several
// numbers.
func (h *Hashids) DecodeOne(id string) (uint64, error) {
	numbers, err := h.Decode(id)
	if err != nil {
		return 0, err
	}
	if len(numbers) != 1 {
		return 0, ErrNotSingle
	}

	return numbers[0], nil
}

// EncodeHex encodes a hexadecimal string, such as a MongoDB ObjectId. It
// returns [ErrInvalidHex] for empty or non-hexadecimal input.
func (h *Hashids) EncodeHex(hex string) (string, error) {
	if hex == "" {
		return "", ErrInvalidHex
	}
	for i := 0; i < len(hex); i++ {
		if !isHexDigit(hex[i]) {
			return "", ErrInvalidHex
		}
	}

	numbers := make([]uint64, 0, len(hex)/hexChunk+1)
	for start := 0; start < len(hex); start += hexChunk {
		end := min(start+hexChunk, len(hex))
		n, err := strconv.ParseUint("1"+hex[start:end], 16, 64)
		if err != nil {
			return "", ErrInvalidHex
		}
		numbers = append(numbers, n)
	}

	return h.encode(numbers), nil
}

// DecodeHex decodes an id made by [Hashids.EncodeHex]. The result is lowercase.
// It returns [ErrInvalidID] for an invalid id.
func (h *Hashids) DecodeHex(id string) (string, error) {
	numbers, err := h.Decode(id)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	for _, n := range numbers {
		b.WriteString(strconv.FormatUint(n, 16)[1:])
	}

	return b.String(), nil
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// pick returns items[index % len(items)].
func pick(items []rune, index uint64) rune {
	return items[index%uint64(len(items))]
}

func shuffle(alphabet, salt []rune) []rune {
	shuffled := slices.Clone(alphabet)
	if len(salt) == 0 {
		return shuffled
	}

	v, p := 0, 0
	for i := len(shuffled) - 1; i > 0; i-- {
		v %= len(salt)
		n := int(salt[v])
		p += n
		j := (n + v + p) % i
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		v++
	}

	return shuffled
}

func hash(number uint64, alphabet []rune) []rune {
	length := uint64(len(alphabet))

	var out []rune
	for {
		out = append(out, alphabet[number%length])
		number /= length
		if number == 0 {
			break
		}
	}
	slices.Reverse(out)

	return out
}

func unhash(input []rune, alphabet []rune) (uint64, bool) {
	length := uint64(len(alphabet))

	var number uint64
	for _, c := range input {
		pos := slices.Index(alphabet, c)
		if pos < 0 {
			return 0, false
		}
		hi, lo := bits.Mul64(number, length)
		if hi != 0 {
			return 0, false
		}
		sum, carry := bits.Add64(lo, uint64(pos), 0)
		if carry != 0 {
			return 0, false
		}
		number = sum
	}

	return number, true
}

// splitRunes splits s at every rune for which sep is true, keeping empty parts
// like strings.Split does.
func splitRunes(s []rune, sep func(rune) bool) [][]rune {
	var parts [][]rune
	start := 0
	for i, c := range s {
		if sep(c) {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}

	return append(parts, s[start:])
}
