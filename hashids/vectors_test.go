package hashids_test

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ozkanozcan/ozsuite-go/hashids"
)

// Vectors from the PHP test suite of hashids/hashids (the library behind
// vinkla/hashids and vinkla/laravel-hashids), so ids made by a PHP application
// keep working.

const customAlphabet = "xzal86grmb4jhysfoqp3we7291kuct5iv0nd"

type vector struct {
	id      string
	numbers []uint64
}

func mustNew(t *testing.T, salt string, length int, alphabet string) *hashids.Hashids {
	t.Helper()
	h, err := hashids.New(salt, length, alphabet)
	if err != nil {
		t.Fatalf("New(%q, %d): %v", salt, length, err)
	}

	return h
}

func checkVectors(t *testing.T, h *hashids.Hashids, cases []vector, minLen int) {
	t.Helper()
	for _, c := range cases {
		got, err := h.Encode(c.numbers)
		if err != nil || got != c.id {
			t.Errorf("Encode(%v) = %q, %v; want %q", c.numbers, got, err, c.id)
		}
		dec, err := h.Decode(c.id)
		if err != nil || !slices.Equal(dec, c.numbers) {
			t.Errorf("Decode(%q) = %v, %v; want %v", c.id, dec, err, c.numbers)
		}
		if utf8.RuneCountInString(c.id) < minLen {
			t.Errorf("%q shorter than %d", c.id, minLen)
		}
	}
}

func TestReferenceVectors(t *testing.T) {
	t.Parallel()

	salt := "this is my salt"
	tests := []struct {
		name    string
		length  int
		numbers []uint64
		id      string
	}{
		{"readme single", 0, []uint64{12345}, "NkK9"},
		{"readme multiple", 0, []uint64{1, 2, 3}, "laHquq"},
		{"min length 8", 8, []uint64{1}, "gB0NV05e"},
		{"min length 12", 12, []uint64{1}, "DngB0NV05ev1"},
		{"int32 max", 0, []uint64{2147483647}, "ykJWW1g"},
		{"uint32 max", 0, []uint64{4294967295}, "j4r6j8Y"},
		{"int64 max", 0, []uint64{9223372036854775807}, "jvNx4BjM5KYjv"},
		{"uint64 max", 0, []uint64{18446744073709551615}, "zXVjmzBamYlqX"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := mustNew(t, salt, tc.length, "")
			got, err := h.Encode(tc.numbers)
			if err != nil || got != tc.id {
				t.Fatalf("Encode = %q, %v; want %q", got, err, tc.id)
			}
			dec, err := h.Decode(tc.id)
			if err != nil || !slices.Equal(dec, tc.numbers) {
				t.Fatalf("Decode = %v, %v; want %v", dec, err, tc.numbers)
			}
		})
	}
}

func TestDefaultParams(t *testing.T) {
	t.Parallel()

	checkVectors(t, mustNew(t, "", 0, hashids.DefaultAlphabet), []vector{
		{"gY", []uint64{0}},
		{"jR", []uint64{1}},
		{"R8ZN0", []uint64{928728}},
		{"o2fXhV", []uint64{1, 2, 3}},
		{"jRfMcP", []uint64{1, 0, 0}},
		{"jQcMcW", []uint64{0, 0, 1}},
		{"gYcxcr", []uint64{0, 0, 0}},
		{"gLpmopgO6", []uint64{1000000000000}},
		{"lEW77X7g527", []uint64{9007199254740991}},
		{"BrtltWt2tyt1tvt7tJt2t1tD", []uint64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}},
		{"G6XOnGQgIpcVcXcqZ4B8Q8B9y", []uint64{10000000000, 0, 0, 0, 999999999999999}},
		{"5KoLLVL49RLhYkppOplM6piwWNNANny8N", []uint64{9007199254740991, 9007199254740991, 9007199254740991}},
		{"BPg3Qx5f8VrvQkS16wpmwIgj9Q4Jsr93gqx", []uint64{1000000001, 1000000002, 1000000003, 1000000004, 1000000005}},
		{"1wfphpilsMtNumCRFRHXIDSqT2UPcWf1hZi3s7tN", []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}},
	}, 0)
}

func TestCustomParams(t *testing.T) {
	t.Parallel()

	checkVectors(t, mustNew(t, "this is my salt", 30, customAlphabet), []vector{
		{"nej1m3d5a6yn875e7gr9kbwpqol02q", []uint64{0}},
		{"dw1nqdp92yrajvl9v6k3gl5mb0o8ea", []uint64{1}},
		{"onqr0bk58p642wldq14djmw21ygl39", []uint64{928728}},
		{"18apy3wlqkjvd5h1id7mn5ore2d06b", []uint64{1, 2, 3}},
		{"o60edky1ng3vl9hbfavwr5pa2q8mb9", []uint64{1, 0, 0}},
		{"o60edky1ng3vlqfbfp4wr5pa2q8mb9", []uint64{0, 0, 1}},
		{"qek2a08gpl575efrfd7yomj9dwbr63", []uint64{0, 0, 0}},
		{"m3d5a6yn875rae8y81a94gr9kbwpqo", []uint64{1000000000000}},
		{"1q3y98ln48w96kpo0wgk314w5mak2d", []uint64{9007199254740991}},
		{"op7qrcdc3cgc2c0cbcrcoc5clce4d6", []uint64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}},
		{"5430bd2jo0lxyfkfjfyojej5adqdy4", []uint64{10000000000, 0, 0, 0, 999999999999999}},
		{"aa5kow86ano1pt3e1aqm239awkt9pk380w9l3q6", []uint64{9007199254740991, 9007199254740991, 9007199254740991}},
		{"mmmykr5nuaabgwnohmml6dakt00jmo3ainnpy2mk", []uint64{1000000001, 1000000002, 1000000003, 1000000004, 1000000005}},
		{"w1hwinuwt1cbs6xwzafmhdinuotpcosrxaz0fahl", []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}},
	}, 30)
}

func TestHexVectors(t *testing.T) {
	t.Parallel()

	type hexCase struct{ id, hex string }
	run := func(t *testing.T, h *hashids.Hashids, cases []hexCase) {
		t.Helper()
		for _, c := range cases {
			got, err := h.EncodeHex(c.hex)
			if err != nil || got != c.id {
				t.Errorf("EncodeHex(%q) = %q, %v; want %q", c.hex, got, err, c.id)
			}
			dec, err := h.DecodeHex(c.id)
			if err != nil || dec != strings.ToLower(c.hex) {
				t.Errorf("DecodeHex(%q) = %q, %v; want %q", c.id, dec, err, strings.ToLower(c.hex))
			}
		}
	}

	run(t, mustNew(t, "", 0, ""), []hexCase{
		{"wpVL4j9g", "deadbeef"},
		{"kmP69lB3xv", "abcdef123456"},
		{"47JWg0kv4VU0G2KBO2", "ABCDDD6666DDEEEEEEEEE"},
		{"y42LW46J9luq3Xq9XMly", "507f1f77bcf86cd799439011"},
		{"m1rO8xBQNquXmLvmO65BUO9KQmj", "f00000fddddddeeeee4444444ababab"},
		{"wBlnMA23NLIQDgw7XxErc2mlNyAjpw", "abcdef123456abcdef123456abcdef123456"},
		{"VwLAoD9BqlT7xn4ZnBXJFmGZ51ZqrBhqrymEyvYLIP199", "f000000000000000000000000000000000000000000000000000f"},
		{"nBrz1rYyV0C0XKNXxB54fWN0yNvVjlip7127Jo3ri0Pqw", "fffffffffffffffffffffffffffffffffffffffffffffffffffff"},
	})
	run(t, mustNew(t, "this is my salt", 30, customAlphabet), []hexCase{
		{"0dbq3jwa8p4b3gk6gb8bv21goerm96", "deadbeef"},
		{"190obdnk4j02pajjdande7aqj628mr", "abcdef123456"},
		{"a1nvl5d9m3yo8pj1fqag8p9pqw4dyl", "ABCDDD6666DDEEEEEEEEE"},
		{"1nvlml93k3066oas3l9lr1wn1k67dy", "507f1f77bcf86cd799439011"},
		{"mgyband33ye3c6jj16yq1jayh6krqjbo", "f00000fddddddeeeee4444444ababab"},
		{"9mnwgllqg1q2tdo63yya35a9ukgl6bbn6qn8", "abcdef123456abcdef123456abcdef123456"},
		{"edjrkn9m6o69s0ewnq5lqanqsmk6loayorlohwd963r53e63xmml29", "f000000000000000000000000000000000000000000000000000f"},
		{"grekpy53r2pjxwyjkl9aw0k3t5la1b8d5r1ex9bgeqmy93eata0eq0", "fffffffffffffffffffffffffffffffffffffffffffffffffffff"},
	})
}

func TestMultibyteAlphabetsAndSalts(t *testing.T) {
	t.Parallel()

	vietnamese := "áàãăâeéèêiíìĩoóòõôơuúùũưyýỳđ"
	tests := []struct {
		salt     string
		length   int
		alphabet string
		numbers  []uint64
		id       string
	}{
		{"", 0, vietnamese, []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "íóuđáìàúãỳăyâôeyiôuĩ"},
		{"世界", 0, vietnamese, []uint64{9007199254740991}, "óôòúỳưúoỳééưýy"},
		{"", 0, "cCsSfFhHuUiItT01", []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "10h10i00s100t010u110C000F1000H0110I1010"},
		{"", 9, "零0一1二2三3四4五5六6七7七8八9九", []uint64{4231}, "5三77九58三九"},
	}
	for _, tc := range tests {
		h := mustNew(t, tc.salt, tc.length, tc.alphabet)
		checkVectors(t, h, []vector{{tc.id, tc.numbers}}, 0)
	}
}

func TestMinLengthPadding(t *testing.T) {
	t.Parallel()

	for _, length := range []int{0, 1, 10, 999, 1000} {
		h := mustNew(t, "", length, "")
		id, err := h.Encode([]uint64{1, 2, 3})
		if err != nil {
			t.Fatal(err)
		}
		dec, err := h.Decode(id)
		if err != nil || !slices.Equal(dec, []uint64{1, 2, 3}) {
			t.Errorf("length %d: Decode = %v, %v", length, dec, err)
		}
		if utf8.RuneCountInString(id) < length {
			t.Errorf("length %d: id has %d characters", length, utf8.RuneCountInString(id))
		}
	}
}

func TestSaltsAndAlphabetsRoundTrip(t *testing.T) {
	t.Parallel()

	punct := "`~!@#$%^&*()-_=+\\|'\";:/?.>,<{[}]"
	salts := []string{
		"", "0", "   ", "this is my salt",
		"abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890" + punct,
		punct, "!áàãăâ eéèê iíìĩ oóòõôơ uúùũư yýỳ đ",
	}
	alphabets := []string{
		"cCsSfFhHuUiItT01", "abdegjklCFHISTUc", "abdegjklmnopqrSF",
		"abdegjklmnopqrvwxyzABDEGJKLMNOPQRVWXYZ1234567890",
		"abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890" + punct,
		punct, "áàãăâeéèêiíìĩoóòõôơuúùũưyýỳđ",
	}
	for _, salt := range salts {
		checkVectorsRoundTrip(t, mustNew(t, salt, 0, ""))
	}
	for _, alphabet := range alphabets {
		checkVectorsRoundTrip(t, mustNew(t, "", 0, alphabet))
	}
}

func checkVectorsRoundTrip(t *testing.T, h *hashids.Hashids) {
	t.Helper()
	id, err := h.Encode([]uint64{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	dec, err := h.Decode(id)
	if err != nil || !slices.Equal(dec, []uint64{1, 2, 3}) {
		t.Errorf("round trip of %q = %v, %v", id, dec, err)
	}
}

func TestBadInput(t *testing.T) {
	t.Parallel()

	h := mustNew(t, "", 0, "")
	if _, err := h.Encode(nil); err != hashids.ErrNoNumbers {
		t.Errorf("Encode(nil) err = %v", err)
	}
	for _, id := range []string{"", "f", "   "} {
		if _, err := h.Decode(id); err != hashids.ErrInvalidID {
			t.Errorf("Decode(%q) err = %v", id, err)
		}
	}
	for _, hex := range []string{"z", "", "12 34"} {
		if _, err := h.EncodeHex(hex); err != hashids.ErrInvalidHex {
			t.Errorf("EncodeHex(%q) err = %v", hex, err)
		}
	}
	if _, err := h.DecodeHex("f"); err != hashids.ErrInvalidID {
		t.Errorf("DecodeHex err = %v", err)
	}
}

func TestTamperedAndForeignIDs(t *testing.T) {
	t.Parallel()

	salted := mustNew(t, "this is my salt", 0, "")
	other := mustNew(t, "another salt", 0, "")
	id := salted.EncodeOne(12345)

	for name, c := range map[string]struct {
		h  *hashids.Hashids
		id string
	}{
		"other salt":      {other, id},
		"appended":        {salted, id + "x"},
		"not an id":       {salted, "not an id"},
		"uint64 overflow": {mustNew(t, "", 0, ""), "ZZZZZZZZZZZZZZZZZZZZZZZZZ"},
	} {
		if _, err := c.h.Decode(c.id); err == nil {
			t.Errorf("%s: Decode(%q) succeeded", name, c.id)
		}
	}
	// PHP trim() semantics: surrounding whitespace is ignored.
	if n, err := salted.DecodeOne(" " + id + "\n"); err != nil || n != 12345 {
		t.Errorf("trimmed id = %d, %v", n, err)
	}
}

func TestAlphabetValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, alphabet string
		length         int
		want           error
	}{
		{"too short", "1234567890", 0, hashids.ErrAlphabetTooShort},
		{"space", "a cdefghijklmnopqrstuvwxyz", 0, hashids.ErrAlphabetHasSpace},
		{"repeats count once", "abcdefgabcdefgabcdefg", 0, hashids.ErrAlphabetTooShort},
		{"negative length", "", -1, hashids.ErrNegativeLength},
	}
	for _, tc := range tests {
		_, err := hashids.New("secret-salt", tc.length, tc.alphabet)
		if !errorsIs(err, tc.want) || !errorsIs(err, hashids.ErrInvalidConfig) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret-salt") {
			t.Errorf("%s: error leaks the salt: %v", tc.name, err)
		}
	}
}

func TestDecodeOne(t *testing.T) {
	t.Parallel()

	h := mustNew(t, "this is my salt", 0, "")
	if n, err := h.DecodeOne(h.EncodeOne(7)); err != nil || n != 7 {
		t.Errorf("DecodeOne = %d, %v", n, err)
	}
	multi, _ := h.Encode([]uint64{1, 2, 3})
	if _, err := h.DecodeOne(multi); err != hashids.ErrNotSingle {
		t.Errorf("multi err = %v", err)
	}
	if _, err := h.DecodeOne("nonsense"); err != hashids.ErrInvalidID {
		t.Errorf("nonsense err = %v", err)
	}
}

func TestNoKeyMaterialInOutput(t *testing.T) {
	t.Parallel()

	h := mustNew(t, "super secret salt", 0, customAlphabet)
	cfg := hashids.ConnectionConfig{Salt: "super secret salt", Alphabet: customAlphabet}
	m, err := hashids.NewManager(hashids.ManagerConfig{Connections: map[string]hashids.ConnectionConfig{"main": cfg}})
	if err != nil {
		t.Fatal(err)
	}
	outputs := []string{
		fmtAll(h), fmtAll(cfg), fmtAll(&cfg), fmtAll(m.Default()), fmtAll(hashids.ManagerConfig{Connections: map[string]hashids.ConnectionConfig{"main": cfg}}),
	}
	for _, out := range outputs {
		if strings.Contains(out, "super secret") || strings.Contains(out, "xzal86") {
			t.Errorf("key material leaked: %s", out)
		}
	}
}
