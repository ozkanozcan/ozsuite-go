package uuid_test

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/uuid"
)

// RFC 9562 appendix A: the same instant (2022-02-22 19:22:22 UTC) as version
// 1, 6 and 7 values.
const (
	rfcV1 = "C232AB00-9414-11EC-B3C8-9F6BDECED846"
	rfcV6 = "1EC9414C-232A-6B00-B3C8-9F6BDECED846"
	rfcV7 = "017F22E2-79B0-7CC3-98C4-DC0C0C07398F"
)

const rfcUnix = 1645557742.0

func TestNameBasedVectors(t *testing.T) {
	cases := []struct {
		version   int
		namespace string
		name      string
		want      string
	}{
		{3, uuid.NSDNS, "python.org", "6fa459ea-ee8a-3ca4-894e-db77e160355e"},
		{5, uuid.NSDNS, "python.org", "886313e1-3b8a-5372-9b90-0c9aee199e5d"},
		{3, uuid.NSDNS, "www.example.com", "5df41881-3aed-3515-88a7-2f4a814cf09e"},
		{5, uuid.NSDNS, "www.example.com", "2ed6657d-e927-568b-95e1-2665a8aea6a2"},
		{5, uuid.NSURL, "http://example.com/", ""}, // only the bits are checked
	}
	for _, tc := range cases {
		got, err := uuid.Generate(tc.version, uuid.WithName(tc.name), uuid.WithNamespace(tc.namespace))
		if err != nil {
			t.Fatalf("v%d %q: %v", tc.version, tc.name, err)
		}
		if tc.want != "" && got.String() != tc.want {
			t.Errorf("v%d %q = %s, want %s", tc.version, tc.name, got, tc.want)
		}
		if got.Version() != tc.version || got.Variant() != uuid.VariantRFC {
			t.Errorf("v%d %q has version %d variant %d", tc.version, tc.name, got.Version(), got.Variant())
		}
	}
}

func TestNameBasedIsDeterministicAndNamespacesDiffer(t *testing.T) {
	a, _ := uuid.V5(uuid.NSDNS, "example.com")
	b, _ := uuid.V5(uuid.NSDNS, "example.com")
	c, _ := uuid.V5(uuid.NSURL, "example.com")
	if a != b || a == c {
		t.Fatalf("a=%s b=%s c=%s", a, b, c)
	}
	for _, ns := range []string{uuid.NSDNS, uuid.NSURL, uuid.NSOID, uuid.NSX500} {
		if !uuid.Validate(ns) {
			t.Errorf("namespace %s is not valid", ns)
		}
	}
	// A namespace in any form Import reads works, like PHP's makeBin.
	d, err := uuid.V5("{6BA7B810-9DAD-11D1-80B4-00C04FD430C8}", "example.com")
	if err != nil || d != mustV5(t, uuid.NSDNS, "example.com") {
		t.Fatalf("braced namespace: %s %v", d, err)
	}
}

func mustV5(t *testing.T, ns, name string) uuid.Uuid {
	t.Helper()
	u, err := uuid.V5(ns, name)
	if err != nil {
		t.Fatal(err)
	}

	return u
}

func TestNameBasedErrors(t *testing.T) {
	if _, err := uuid.V3(uuid.NSDNS, ""); !errors.Is(err, uuid.ErrNameRequired) {
		t.Errorf("empty name: %v", err)
	}
	if _, err := uuid.V5("nope", "x"); !errors.Is(err, uuid.ErrNamespaceRequired) {
		t.Errorf("bad namespace: %v", err)
	}
	if _, err := uuid.Generate(3, uuid.WithName("x")); !errors.Is(err, uuid.ErrNamespaceRequired) {
		t.Errorf("missing namespace: %v", err)
	}
	if _, err := uuid.Generate(2); !errors.Is(err, uuid.ErrUnsupportedVersion) {
		t.Errorf("v2: %v", err)
	}
	for _, v := range []int{0, 9, -1, 15} {
		if _, err := uuid.Generate(v); !errors.Is(err, uuid.ErrInvalidVersion) {
			t.Errorf("version %d: %v", v, err)
		}
	}
}

func TestRFC9562FieldLayouts(t *testing.T) {
	v1 := uuid.MustParse(rfcV1)
	v6 := uuid.MustParse(rfcV6)
	v7 := uuid.MustParse(rfcV7)

	for _, c := range []struct {
		u    uuid.Uuid
		ver  int
		time float64
		node string
	}{
		{v1, 1, rfcUnix, "9f6bdeced846"},
		{v6, 6, rfcUnix, "9f6bdeced846"},
		{v7, 7, 1645557742.000, ""},
	} {
		if c.u.Version() != c.ver || c.u.Variant() != uuid.VariantRFC {
			t.Errorf("%s: version %d variant %d", c.u, c.u.Version(), c.u.Variant())
		}
		got, ok := c.u.Time()
		if !ok || math.Abs(got-c.time) > 1e-6 {
			t.Errorf("%s: time %v %v, want %v", c.u, got, ok, c.time)
		}
		node, ok := c.u.Node()
		if c.node == "" && ok || c.node != "" && (!ok || node != c.node) {
			t.Errorf("%s: node %q %v, want %q", c.u, node, ok, c.node)
		}
	}
	// Version 6 is version 1 with the time fields reordered: the same instant.
	t1, _ := v1.Time()
	t6, _ := v6.Time()
	if t1 != t6 {
		t.Errorf("v1 time %v differs from v6 time %v", t1, t6)
	}
	// time_hi, time_mid, time_low, the sortable order.
	if got := uuid.MustParse(rfcV6).UUIDOrdered(); got != "6b00232a1ec9414c" {
		t.Errorf("ordered = %s", got)
	}
}

func TestGeneratedVersionAndVariantBits(t *testing.T) {
	for _, version := range []int{1, 3, 4, 5, 6, 7, 8} {
		for i := 0; i < 50; i++ {
			u, err := uuid.Generate(version, uuid.WithName("name"), uuid.WithNamespace(uuid.NSDNS))
			if err != nil {
				t.Fatalf("v%d: %v", version, err)
			}
			b := u.Bytes()
			if int(b[6]>>4) != version || u.Version() != version {
				t.Fatalf("v%d: version bits of %s", version, u)
			}
			if b[8]&0xC0 != 0x80 || u.Variant() != uuid.VariantRFC {
				t.Fatalf("v%d: variant bits of %s", version, u)
			}
			if !uuid.Validate(u.String()) {
				t.Fatalf("v%d: %s is not valid", version, u)
			}
		}
	}
}

func TestTimeAndNodeOnlyForTimeVersions(t *testing.T) {
	for _, version := range []int{3, 4, 5, 8} {
		u, _ := uuid.Generate(version, uuid.WithName("x"), uuid.WithNamespace(uuid.NSDNS))
		if _, ok := u.Time(); ok {
			t.Errorf("v%d has a time", version)
		}
		if _, ok := u.Node(); ok {
			t.Errorf("v%d has a node", version)
		}
	}
	if _, ok := uuid.V7().Node(); ok {
		t.Error("v7 has a node")
	}
	if _, ok := uuid.Nil().Time(); ok {
		t.Error("nil has a time")
	}
}

func TestV7TimeIsNow(t *testing.T) {
	got, ok := uuid.V7().Time()
	if !ok || math.Abs(got-nowSeconds()) > 5 {
		t.Fatalf("v7 time %v, now %v", got, nowSeconds())
	}
	got, _ = uuid.V1("").Time()
	if math.Abs(got-nowSeconds()) > 5 {
		t.Fatalf("v1 time %v", got)
	}
	got, _ = uuid.V6("").Time()
	if math.Abs(got-nowSeconds()) > 5 {
		t.Fatalf("v6 time %v", got)
	}
}

func TestV7Layout(t *testing.T) {
	u := uuid.V7()
	b := u.Bytes()
	if b[6]>>4 != 7 {
		t.Fatalf("version nibble of %s", u)
	}
	// The 12 bit counter sits in rand_a, right after the version.
	if (uint16(b[6]&0x0F)<<8 | uint16(b[7])) > 0x0FFF {
		t.Fatal("counter out of range")
	}
}

func TestMonotonicOrdering(t *testing.T) {
	gens := map[string]func() uuid.Uuid{
		"v7": uuid.V7,
		"v6": func() uuid.Uuid { return uuid.V6("") },
	}
	for name, gen := range gens {
		prev := gen().String()
		for i := 0; i < 20000; i++ { // far more than 4096 per millisecond
			next := gen().String()
			if next <= prev {
				t.Fatalf("%s: %s is not after %s (value %d)", name, next, prev, i)
			}
			prev = next
		}
	}
}

func TestMonotonicOrderingAcrossGoroutines(t *testing.T) {
	const workers, each = 8, 2000
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		seen = map[uuid.Uuid]bool{}
	)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]uuid.Uuid, 0, each*3)
			for range each {
				local = append(local, uuid.V7(), uuid.V6(""), uuid.V1(""))
			}
			mu.Lock()
			defer mu.Unlock()
			for _, u := range local {
				if seen[u] {
					t.Errorf("duplicate %s", u)
				}
				seen[u] = true
			}
		}()
	}
	wg.Wait()
	if len(seen) != workers*each*3 {
		t.Fatalf("%d unique values", len(seen))
	}
}

func TestV1IsUniqueAndTimeIncreases(t *testing.T) {
	prev, _ := uuid.V1("").Time()
	for i := 0; i < 5000; i++ {
		next, _ := uuid.V1("").Time()
		if next < prev {
			t.Fatalf("v1 time went back: %v after %v", next, prev)
		}
		prev = next
	}
}

func TestNodes(t *testing.T) {
	for _, node := range []string{"00:1a:2b:3c:4d:5e", "00-1A-2B-3C-4D-5E", "001a2b3c4d5e", "urn:uuid:001a2b3c4d5e"} {
		for _, u := range []uuid.Uuid{uuid.V1(node), uuid.V6(node)} {
			got, ok := u.Node()
			if !ok || got != "001a2b3c4d5e" {
				t.Errorf("node %q gave %q", node, got)
			}
		}
	}
	u, _ := uuid.Generate(1, uuid.WithNodeBytes([]byte{1, 2, 3, 4, 5, 6}))
	if n, _ := u.Node(); n != "010203040506" {
		t.Errorf("WithNodeBytes: %s", n)
	}

	// An invalid node is ignored and a random multicast node is used.
	for _, node := range []string{"", "zz", "00:1a:2b", "00:1a:2b:3c:4d:5e:6f"} {
		u := uuid.V1(node)
		n := mustNode(t, u)
		if n == "001a2b3c4d5e" || n[1] != '1' && n[1] != '3' && n[1] != '5' && n[1] != '7' && n[1] != '9' && n[1] != 'b' && n[1] != 'd' && n[1] != 'f' {
			t.Errorf("node %q: random node %s lacks the multicast bit", node, n)
		}
	}
}

func TestValidNode(t *testing.T) {
	for node, want := range map[string]bool{"00:1a:2b:3c:4d:5e": true, "001a2b3c4d5e": true, "": false, "zz": false, "001a2b": false} {
		if uuid.ValidNode(node) != want {
			t.Errorf("ValidNode(%q) = %v", node, !want)
		}
	}
}

func mustNode(t *testing.T, u uuid.Uuid) string {
	t.Helper()
	n, ok := u.Node()
	if !ok {
		t.Fatal("no node")
	}

	return n
}

func TestV8(t *testing.T) {
	custom := []byte("0123456789abcdef")
	u := uuid.V8(custom)
	want := append([]byte(nil), custom...)
	want[6] = want[6]&0x0F | 0x80
	want[8] = want[8]&0x3F | 0x80
	if !bytes.Equal(u.Bytes(), want) {
		t.Errorf("16 bytes verbatim: %x", u.Bytes())
	}
	// Other lengths are hashed with SHA-256, so the result is stable.
	a, b := uuid.V8([]byte("hello")), uuid.V8([]byte("hello"))
	if a != b || a.Version() != 8 {
		t.Errorf("hashed data: %s %s", a, b)
	}
	// sha256("hello") = 2cf24dba5fb0a30e26e83b2ac5b9e29e...
	if a.String() != "2cf24dba-5fb0-830e-a6e8-3b2ac5b9e29e" {
		t.Errorf("sha256 of hello: %s", a)
	}
	if uuid.V8(nil) == uuid.V8(nil) {
		t.Error("nil data must be random")
	}
	if uuid.V8([]byte{}) != uuid.V8([]byte{}) {
		t.Error("empty non-nil data is hashed")
	}
}

func TestParseAndValidate(t *testing.T) {
	good := []string{
		"550e8400-e29b-41d4-a716-446655440000",
		"550E8400-E29B-41D4-A716-446655440000",
		uuid.NIL,
		"ffffffff-ffff-ffff-ffff-ffffffffffff",
		"00000000-0000-0000-0000-00000000000f",
	}
	for _, s := range good {
		if !uuid.Validate(s) {
			t.Errorf("Validate(%q) = false", s)
		}
		u, err := uuid.Parse(s)
		if err != nil || !strings.EqualFold(u.String(), s) {
			t.Errorf("Parse(%q) = %s, %v", s, u, err)
		}
	}
	bad := []string{
		"", "550e8400", "550e8400e29b41d4a716446655440000",
		"{550e8400-e29b-41d4-a716-446655440000}",
		"urn:uuid:550e8400-e29b-41d4-a716-446655440000",
		"550e8400-e29b-41d4-a716-44665544000",
		"550e8400-e29b-41d4-a716-4466554400000",
		"550e8400-e29b-41d4-a716-44665544000g",
		"550e8400_e29b_41d4_a716_446655440000",
		"550e8400-e29b-41d4-a716-446655440000\n",
		" 550e8400-e29b-41d4-a716-446655440000",
		"550e84-00e29b-41d4-a716-446655440000",
		"zzzzzzzz-zzzz-zzzz-zzzz-zzzzzzzzzzzz",
		strings.Repeat("-", 36),
	}
	for _, s := range bad {
		if uuid.Validate(s) {
			t.Errorf("Validate(%q) = true", s)
		}
		if _, err := uuid.Parse(s); !errors.Is(err, uuid.ErrInvalidUuid) {
			t.Errorf("Parse(%q): %v", s, err)
		}
	}
}

func TestImportIsLenient(t *testing.T) {
	want := "550e8400-e29b-41d4-a716-446655440000"
	for _, s := range []string{
		want,
		"550E8400-E29B-41D4-A716-446655440000",
		"550e8400e29b41d4a716446655440000",
		"{550e8400-e29b-41d4-a716-446655440000}",
		"urn:uuid:550e8400-e29b-41d4-a716-446655440000",
		"URN:UUID:550E8400-E29B-41D4-A716-446655440000",
		"550e8400 e29b 41d4 a716 446655440000",
	} {
		u, err := uuid.Import(s)
		if err != nil || u.String() != want {
			t.Errorf("Import(%q) = %s, %v", s, u, err)
		}
	}
	for _, s := range []string{"", "550e8400", "not a uuid", want + "0", "urn:uuid:"} {
		if _, err := uuid.Import(s); !errors.Is(err, uuid.ErrInvalidUuid) {
			t.Errorf("Import(%q): %v", s, err)
		}
	}
}

func TestProperties(t *testing.T) {
	u := uuid.MustParse("019d05e8-dfa1-7009-a8f7-4e1c868ccfa4")
	if u.String() != "019d05e8-dfa1-7009-a8f7-4e1c868ccfa4" {
		t.Error(u.String())
	}
	if u.Hex() != "019d05e8dfa17009a8f74e1c868ccfa4" {
		t.Error(u.Hex())
	}
	if u.URN() != "urn:uuid:019d05e8-dfa1-7009-a8f7-4e1c868ccfa4" {
		t.Error(u.URN())
	}
	if u.UUIDOrdered() != "7009dfa1019d05e8" {
		t.Error(u.UUIDOrdered())
	}
	if u.Version() != 7 || u.Variant() != 1 {
		t.Error(u.Version(), u.Variant())
	}
	b := u.Bytes()
	b[0] = 0xFF
	if u.Bytes()[0] == 0xFF {
		t.Error("Bytes must return a copy")
	}
}

func TestVariants(t *testing.T) {
	for _, c := range []struct {
		s    string
		want int
	}{
		{"00000000-0000-0000-0000-000000000000", uuid.VariantNCS},
		{"00000000-0000-0000-7f00-000000000000", uuid.VariantNCS},
		{"00000000-0000-0000-8000-000000000000", uuid.VariantRFC},
		{"00000000-0000-0000-bf00-000000000000", uuid.VariantRFC},
		{"00000000-0000-0000-c000-000000000000", uuid.VariantMicrosoft},
		{"00000000-0000-0000-df00-000000000000", uuid.VariantMicrosoft},
		{"00000000-0000-0000-e000-000000000000", uuid.VariantReserved},
		{"00000000-0000-0000-ff00-000000000000", uuid.VariantReserved},
	} {
		if got := uuid.MustParse(c.s).Variant(); got != c.want {
			t.Errorf("variant of %s = %d, want %d", c.s, got, c.want)
		}
	}
}

func TestNilAndCompare(t *testing.T) {
	if !uuid.Nil().IsNil() || uuid.Nil().String() != uuid.NIL || !(uuid.Uuid{}).IsNil() {
		t.Error("nil UUID")
	}
	if uuid.V4().IsNil() {
		t.Error("v4 is not nil")
	}
	if !uuid.IsNilUuid(uuid.NIL) || !uuid.IsNilUuid("{00000000-0000-0000-0000-000000000000}") ||
		uuid.IsNilUuid(uuid.FastUuid()) || uuid.IsNilUuid("garbage") {
		t.Error("IsNilUuid")
	}
	if uuid.NilUuid() != uuid.NIL {
		t.Error("NilUuid")
	}

	a := "550e8400-e29b-41d4-a716-446655440000"
	if !uuid.Compare(a, strings.ToUpper(a)) || !uuid.Compare(a, "urn:uuid:"+a) {
		t.Error("equal values must compare equal")
	}
	if uuid.Compare(a, uuid.NIL) {
		t.Error("different values")
	}
	if uuid.Compare("bad", "bad") || uuid.Compare("bad", "worse") || uuid.Compare(a, "bad") {
		t.Error("invalid input must never compare equal")
	}
}

func TestBinaryRoundTrips(t *testing.T) {
	for _, u := range []uuid.Uuid{uuid.V4(), uuid.V7(), uuid.V1(""), uuid.V6(""), uuid.Nil()} {
		b := u.Bytes()
		if len(b) != 16 || !uuid.IsValidBinaryUuid(b) {
			t.Fatal("binary length")
		}
		back, err := uuid.FromBytes(b)
		if err != nil || back != u {
			t.Errorf("FromBytes: %s %v", back, err)
		}
		s, err := uuid.BinaryToUuid(b)
		if err != nil || s != u.String() {
			t.Errorf("BinaryToUuid: %s %v", s, err)
		}
		b2, err := uuid.UuidToBinary(u.String())
		if err != nil || !bytes.Equal(b, b2) {
			t.Errorf("UuidToBinary: %x %v", b2, err)
		}
	}
	if _, err := uuid.FromBytes(make([]byte, 15)); !errors.Is(err, uuid.ErrInvalidLength) {
		t.Error("15 bytes")
	}
	if _, err := uuid.BinaryToUuid(make([]byte, 17)); !errors.Is(err, uuid.ErrInvalidLength) {
		t.Error("17 bytes")
	}
	if uuid.IsValidBinaryUuid(nil) || uuid.IsValidBinaryUuid(make([]byte, 36)) {
		t.Error("IsValidBinaryUuid")
	}
	if _, err := uuid.UuidToBinary("nope"); !errors.Is(err, uuid.ErrInvalidUuid) {
		t.Error("UuidToBinary nope")
	}
}

func TestSqlServerGuid(t *testing.T) {
	const sql = "825B076B-44EC-E511-80DC-00155D0ABC54"
	const std = "6b075b82-ec44-11e5-80dc-00155d0abc54"

	u, err := uuid.ImportFromSqlServer(sql)
	if err != nil || u.String() != std {
		t.Fatalf("import: %s %v", u, err)
	}
	if u.ToSqlServer() != sql {
		t.Errorf("export: %s", u.ToSqlServer())
	}
	if got, err := uuid.UuidFromSqlServer(sql); err != nil || got != std {
		t.Errorf("UuidFromSqlServer: %s %v", got, err)
	}
	if got, err := uuid.UuidToSqlServer(std); err != nil || got != sql {
		t.Errorf("UuidToSqlServer: %s %v", got, err)
	}

	bin, err := uuid.UuidToSqlServerBinary(std)
	if err != nil || len(bin) != 16 {
		t.Fatalf("binary: %x %v", bin, err)
	}
	want := []byte{0x82, 0x5B, 0x07, 0x6B, 0x44, 0xEC, 0xE5, 0x11, 0x80, 0xDC, 0x00, 0x15, 0x5D, 0x0A, 0xBC, 0x54}
	if !bytes.Equal(bin, want) {
		t.Errorf("binary = %x, want %x", bin, want)
	}
	if got, err := uuid.SqlServerBinaryToUuid(bin); err != nil || got != std {
		t.Errorf("SqlServerBinaryToUuid: %s %v", got, err)
	}

	// Round trips for random values.
	for range 100 {
		v := uuid.V4()
		back, err := uuid.ImportFromSqlServer(v.ToSqlServer())
		if err != nil || back != v {
			t.Fatalf("text round trip of %s", v)
		}
		back, err = uuid.ImportFromSqlServerBinary(v.ToSqlServerBinary())
		if err != nil || back != v {
			t.Fatalf("binary round trip of %s", v)
		}
	}

	if _, err := uuid.ImportFromSqlServer("123"); !errors.Is(err, uuid.ErrInvalidGuid) {
		t.Error("short GUID")
	}
	if _, err := uuid.SqlServerBinaryToUuid(make([]byte, 5)); !errors.Is(err, uuid.ErrInvalidLength) {
		t.Error("short binary")
	}
	if _, err := uuid.UuidToSqlServer("bad"); !errors.Is(err, uuid.ErrInvalidUuid) {
		t.Error("bad uuid")
	}
	if !uuid.IsSqlServerGuid(sql) || uuid.IsSqlServerGuid("nope") {
		t.Error("IsSqlServerGuid")
	}
}

func TestStrHelpers(t *testing.T) {
	if v, ok := uuid.UuidVersion(uuid.FastUuid()); !ok || v != 4 {
		t.Error("FastUuid")
	}
	if v, ok := uuid.UuidVersion(uuid.FastOrderedUuid()); !ok || v != 7 {
		t.Error("FastOrderedUuid")
	}
	if v, ok := uuid.UuidVersion(uuid.TimeBasedUuid()); !ok || v != 1 {
		t.Error("TimeBasedUuid")
	}
	if v, ok := uuid.UuidVersion(uuid.ReorderedTimeUuid()); !ok || v != 6 {
		t.Error("ReorderedTimeUuid")
	}
	if v, ok := uuid.UuidVersion(uuid.CustomUuid(nil)); !ok || v != 8 {
		t.Error("CustomUuid")
	}
	if _, ok := uuid.UuidVersion("nope"); ok {
		t.Error("UuidVersion of garbage")
	}
	if got, err := uuid.NameUuidSha1("python.org", ""); err != nil || got != "886313e1-3b8a-5372-9b90-0c9aee199e5d" {
		t.Errorf("NameUuidSha1: %s %v", got, err)
	}
	if got, err := uuid.NameUuidMd5("python.org", uuid.NSDNS); err != nil || got != "6fa459ea-ee8a-3ca4-894e-db77e160355e" {
		t.Errorf("NameUuidMd5: %s %v", got, err)
	}
	if _, err := uuid.NameUuidMd5("", ""); err == nil {
		t.Error("empty name")
	}
	if ts, ok := uuid.UuidTimestamp(rfcV7); !ok || ts != 1645557742 {
		t.Errorf("UuidTimestamp: %v %v", ts, ok)
	}
	if _, ok := uuid.UuidTimestamp(uuid.FastUuid()); ok {
		t.Error("v4 has no timestamp")
	}
	if !uuid.FastIsUuid(uuid.FastUuid()) || uuid.FastIsUuid("x") {
		t.Error("FastIsUuid")
	}
	for name, b := range map[string][]byte{
		"FastBinaryUuid":          uuid.FastBinaryUuid(),
		"FastBinaryOrderedUuid":   uuid.FastBinaryOrderedUuid(),
		"BinaryTimeBasedUuid":     uuid.BinaryTimeBasedUuid(),
		"BinaryReorderedTimeUuid": uuid.BinaryReorderedTimeUuid(),
		"BinaryCustomUuid":        uuid.BinaryCustomUuid([]byte("x")),
	} {
		if len(b) != 16 {
			t.Errorf("%s has %d bytes", name, len(b))
		}
	}
}

func TestScanValueAndJSON(t *testing.T) {
	u := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")

	v, err := u.Value()
	if err != nil || v != u.String() {
		t.Fatalf("Value: %v %v", v, err)
	}
	var s uuid.Uuid
	for _, src := range []any{u.String(), []byte(u.String()), u.Bytes(), "{550E8400-E29B-41D4-A716-446655440000}", u} {
		s = uuid.Uuid{}
		if err := s.Scan(src); err != nil || s != u {
			t.Errorf("Scan(%v): %s %v", src, s, err)
		}
	}
	if err := s.Scan(nil); err != nil || !s.IsNil() {
		t.Error("Scan(nil)")
	}
	if err := s.Scan(42); err == nil {
		t.Error("Scan(int)")
	}
	if err := s.Scan("bad"); err == nil {
		t.Error("Scan(bad)")
	}

	type payload struct {
		ID   uuid.Uuid       `json:"id"`
		Bin  uuid.BinaryUuid `json:"bin"`
		Next *uuid.Uuid      `json:"next"`
	}
	data, err := json.Marshal(payload{ID: u, Bin: uuid.NewBinaryUuid(u)})
	if err != nil || string(data) != `{"id":"550e8400-e29b-41d4-a716-446655440000","bin":"550e8400-e29b-41d4-a716-446655440000","next":null}` {
		t.Fatalf("json: %s %v", data, err)
	}
	var back payload
	if err := json.Unmarshal(data, &back); err != nil || back.ID != u || back.Bin.Uuid != u || back.Next != nil {
		t.Fatalf("unjson: %+v %v", back, err)
	}
	if err := json.Unmarshal([]byte(`{"id":"nope"}`), &back); err == nil {
		t.Error("invalid JSON value must fail")
	}
	if err := json.Unmarshal([]byte(`{"id":"urn:uuid:550e8400-e29b-41d4-a716-446655440000"}`), &back); err == nil {
		t.Error("JSON input is strict")
	}
}

func TestBinaryUuidCast(t *testing.T) {
	u := uuid.V7()
	b := uuid.NewBinaryUuid(u)

	v, err := b.Value()
	if err != nil || !bytes.Equal(v.([]byte), u.Bytes()) {
		t.Fatalf("Value: %v %v", v, err)
	}
	var back uuid.BinaryUuid
	if err := back.Scan(v); err != nil || back != b {
		t.Fatalf("Scan bytes: %v", err)
	}
	// The text form is accepted too, for mixed storage.
	back = uuid.BinaryUuid{}
	if err := back.Scan(u.String()); err != nil || back != b {
		t.Fatalf("Scan text: %v", err)
	}
	if err := back.Scan([]byte{1, 2, 3}); err == nil {
		t.Error("3 bytes must fail")
	}
	var _ driver.Valuer = b
	if b.String() != u.String() {
		t.Error("String")
	}
}

func TestSqlServerGuidCast(t *testing.T) {
	u := uuid.MustParse("6b075b82-ec44-11e5-80dc-00155d0abc54")
	g := uuid.NewSqlServerGuid(u)

	v, err := g.Value()
	if err != nil || !bytes.Equal(v.([]byte), u.ToSqlServerBinary()) {
		t.Fatalf("Value: %v %v", v, err)
	}
	var back uuid.SqlServerGuid
	if err := back.Scan(v); err != nil || back != g {
		t.Fatalf("Scan bytes: %v", err)
	}
	back = uuid.SqlServerGuid{}
	if err := back.Scan("825B076B-44EC-E511-80DC-00155D0ABC54"); err != nil || back != g {
		t.Fatalf("Scan text: %v", err)
	}
	if err := back.Scan(1.5); err == nil {
		t.Error("float must fail")
	}
	if err := back.Scan(nil); err != nil || !back.IsNil() {
		t.Error("nil")
	}
	data, _ := json.Marshal(g)
	if string(data) != `"6b075b82-ec44-11e5-80dc-00155d0abc54"` {
		t.Errorf("json: %s", data)
	}
}

func TestConversionSQLAndDatabaseInfo(t *testing.T) {
	for driver, needles := range map[string][]string{
		"mysql":   {"ALTER TABLE `users` ADD COLUMN `id_binary` BINARY(16)", "UNHEX(REPLACE(`id`, '-', ''))"},
		"mariadb": {"BINARY(16)"},
		"pgsql":   {`ALTER TABLE "users" ADD COLUMN "id_binary" bytea`, "decode(replace(\"id\", '-', ''), 'hex')"},
		"sqlite":  {"ADD COLUMN `id_binary` BLOB", "unhex(replace(`id`"},
		"sqlsrv":  {"ALTER TABLE [users] ADD [id_guid] uniqueidentifier NULL", "sp_rename 'users.id_guid'"},
		"oracle":  {"MySQL syntax"},
	} {
		sql := uuid.ConversionSQL("users", "id", driver)
		for _, n := range needles {
			if !strings.Contains(sql, n) {
				t.Errorf("%s: missing %q in\n%s", driver, n, sql)
			}
		}
		if strings.Contains(sql, "{table}") || strings.Contains(sql, "{column}") {
			t.Errorf("%s: placeholder left", driver)
		}
	}

	if info := uuid.DatabaseInfo("pgsql"); info.ColumnType != "bytea" || info.StorageBytes != 16 || info.SupportsNativeUuid != "true" || info.Note == "" {
		t.Errorf("pgsql: %+v", info)
	}
	if info := uuid.DatabaseInfo("sqlsrv"); info.ColumnType != "uniqueidentifier" || !info.SupportsEndiannessConversion {
		t.Errorf("sqlsrv: %+v", info)
	}
	if info := uuid.DatabaseInfo("sqlite"); info.ColumnType != "BLOB" || info.SupportsNativeUuid != "false" {
		t.Errorf("sqlite: %+v", info)
	}
	if info := uuid.DatabaseInfo("mariadb"); info.Driver != "mariadb" || info.ColumnType != "BINARY(16)" {
		t.Errorf("mariadb: %+v", info)
	}
	if info := uuid.DatabaseInfo("db2"); info.SupportsNativeUuid != "unknown" || info.Driver != "db2" {
		t.Errorf("unknown: %+v", info)
	}
}

func TestUniqueness(t *testing.T) {
	seen := map[uuid.Uuid]bool{}
	for range 10000 {
		u := uuid.V4()
		if seen[u] {
			t.Fatal("duplicate v4")
		}
		seen[u] = true
	}
}
