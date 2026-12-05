package uuid

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

// Option adjusts [Generate].
type Option func(*options)

type options struct {
	node      []byte // 6 bytes, or nil for a random node
	name      string
	namespace string
	data      []byte
}

// WithNode sets the node of a version 1 or 6 UUID, usually a MAC address, as 12
// hexadecimal digits. Separators and a "urn:uuid:" prefix are ignored. A value
// that is not 6 bytes of hexadecimal is ignored and a random node is used, like
// the PHP library.
func WithNode(node string) Option {
	return func(o *options) { o.node = parseNode(node) }
}

// WithNodeBytes sets the node of a version 1 or 6 UUID from 6 bytes. Any other
// length is ignored and a random node is used.
func WithNodeBytes(node []byte) Option {
	return func(o *options) {
		if len(node) == 6 {
			o.node = append([]byte(nil), node...)
		}
	}
}

// WithName sets the name of a version 3 or 5 UUID.
func WithName(name string) Option { return func(o *options) { o.name = name } }

// WithNamespace sets the namespace of a version 3 or 5 UUID: one of NSDNS,
// NSURL, NSOID, NSX500 or any UUID in a form [Import] reads.
func WithNamespace(namespace string) Option { return func(o *options) { o.namespace = namespace } }

// WithData sets the data of a version 8 UUID, see [V8].
func WithData(data []byte) Option { return func(o *options) { o.data = data } }

// Generate creates a UUID of the given version (1, 3, 4, 5, 6, 7 or 8), like
// Uuid::generate in the PHP library. Version 3 and 5 need [WithName] and
// [WithNamespace]; version 1 and 6 take [WithNode]; version 8 takes
// [WithData]. Version 2 returns [ErrUnsupportedVersion] and any other number
// [ErrInvalidVersion].
func Generate(version int, opts ...Option) (Uuid, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}

	switch version {
	case 1:
		return newV1(o.node), nil
	case 3:
		return newNameBased(3, o.namespace, o.name)
	case 4:
		return V4(), nil
	case 5:
		return newNameBased(5, o.namespace, o.name)
	case 6:
		return newV6(o.node), nil
	case 7:
		return V7(), nil
	case 8:
		return V8(o.data), nil
	case 2:
		return Uuid{}, ErrUnsupportedVersion
	default:
		return Uuid{}, ErrInvalidVersion
	}
}

// V1 returns a time based UUID. An empty node means a random one, otherwise
// see [WithNode]. A real MAC address exposes the machine, prefer [V7].
func V1(node string) Uuid { return newV1(parseNode(node)) }

// V3 returns the name based UUID of name in namespace, using MD5.
func V3(namespace, name string) (Uuid, error) { return newNameBased(3, namespace, name) }

// V4 returns a random UUID.
func V4() Uuid {
	var u Uuid
	fillRandom(u.b[:])

	return stamp(u, 4)
}

// V5 returns the name based UUID of name in namespace, using SHA-1.
func V5(namespace, name string) (Uuid, error) { return newNameBased(5, namespace, name) }

// V6 returns a time based UUID with the time fields in sortable order, per RFC
// 9562 section 5.6. An empty node means a random one, see [V1].
func V6(node string) Uuid { return newV6(parseNode(node)) }

// V7 returns a UUID made of a 48 bit Unix millisecond timestamp and random
// bits, per RFC 9562 section 5.7. It is monotonic within the process: the 12
// bit rand_a field counts the values made in one millisecond, when it
// overflows the timestamp moves one millisecond ahead, and a clock that goes
// backwards never lowers the timestamp. Values from one process therefore sort
// in creation order.
func V7() Uuid {
	ms, seq := nextV7()
	var u Uuid
	fillRandom(u.b[8:])
	u.b[0] = byte(ms >> 40)
	u.b[1] = byte(ms >> 32)
	u.b[2] = byte(ms >> 24)
	u.b[3] = byte(ms >> 16)
	u.b[4] = byte(ms >> 8)
	u.b[5] = byte(ms)
	u.b[6] = byte(seq >> 8)
	u.b[7] = byte(seq)

	return stamp(u, 7)
}

// V8 returns a custom UUID, like the PHP library: nil data gives 122 random
// bits, exactly 16 bytes are used as they are, and any other data is hashed
// with SHA-256 and the first 16 bytes are used, so the same data always gives
// the same UUID. The version and variant bits are always set.
func V8(data []byte) Uuid {
	var u Uuid
	switch {
	case data == nil:
		fillRandom(u.b[:])
	case len(data) == 16:
		copy(u.b[:], data)
	default:
		sum := sha256.Sum256(data)
		copy(u.b[:], sum[:16])
	}

	return stamp(u, 8)
}

func newV1(node []byte) Uuid {
	ts := nextGregorian()
	var u Uuid
	u.b[0] = byte(ts >> 24)
	u.b[1] = byte(ts >> 16)
	u.b[2] = byte(ts >> 8)
	u.b[3] = byte(ts)
	u.b[4] = byte(ts >> 40)
	u.b[5] = byte(ts >> 32)
	u.b[6] = byte(ts >> 56)
	u.b[7] = byte(ts >> 48)
	fillRandom(u.b[8:10])
	copy(u.b[10:], nodeOrRandom(node))

	return stamp(u, 1)
}

func newV6(node []byte) Uuid {
	ts := nextGregorian()
	var u Uuid
	u.b[0] = byte(ts >> 52)
	u.b[1] = byte(ts >> 44)
	u.b[2] = byte(ts >> 36)
	u.b[3] = byte(ts >> 28)
	u.b[4] = byte(ts >> 20)
	u.b[5] = byte(ts >> 12)
	u.b[6] = byte(ts>>8) & 0x0F
	u.b[7] = byte(ts)
	fillRandom(u.b[8:10])
	copy(u.b[10:], nodeOrRandom(node))

	return stamp(u, 6)
}

func newNameBased(version int, namespace, name string) (Uuid, error) {
	if name == "" {
		return Uuid{}, ErrNameRequired
	}
	ns, err := Import(namespace)
	if err != nil {
		return Uuid{}, ErrNamespaceRequired
	}

	var u Uuid
	if version == 3 {
		h := md5.New()
		h.Write(ns.b[:])
		h.Write([]byte(name))
		copy(u.b[:], h.Sum(nil))
	} else {
		h := sha1.New()
		h.Write(ns.b[:])
		h.Write([]byte(name))
		copy(u.b[:], h.Sum(nil)[:16])
	}

	return stamp(u, version), nil
}

// stamp sets the version and the RFC variant bits.
func stamp(u Uuid, version int) Uuid {
	u.b[6] = u.b[6]&0x0F | byte(version)<<4
	u.b[8] = u.b[8]&0x3F | 0x80

	return u
}

func fillRandom(b []byte) {
	// crypto/rand.Read never returns an error since Go 1.24: it crashes the
	// program when the system has no randomness.
	_, _ = rand.Read(b)
}

func nodeOrRandom(node []byte) []byte {
	if node != nil {
		return node
	}
	random := make([]byte, 6)
	fillRandom(random)
	random[0] |= 1 // the multicast bit marks a node that is not a real MAC address

	return random
}

func parseNode(node string) []byte {
	if node == "" {
		return nil
	}
	if len(node) >= 9 && node[:9] == "urn:uuid:" {
		node = node[9:]
	}
	digits := make([]byte, 0, 12)
	for i := 0; i < len(node); i++ {
		if isHex(node[i]) {
			digits = append(digits, node[i])
		}
	}
	if len(digits) != 12 {
		return nil
	}
	out := make([]byte, 6)
	if _, err := hex.Decode(out, digits); err != nil {
		return nil
	}

	return out
}

var clock struct {
	sync.Mutex
	lastGregorian int64
	lastMillis    int64
	sequence      uint16
}

// nextGregorian returns the current time in 100 nanosecond intervals since
// 1582-10-15, at least one more than the previous call.
func nextGregorian() int64 {
	clock.Lock()
	defer clock.Unlock()

	ts := time.Now().UnixNano()/100 + gregorianOffset
	if ts <= clock.lastGregorian {
		ts = clock.lastGregorian + 1
	}
	clock.lastGregorian = ts

	return ts
}

// nextV7 returns the timestamp in milliseconds and the 12 bit counter for the
// next version 7 value.
func nextV7() (int64, uint16) {
	clock.Lock()
	defer clock.Unlock()

	ms := time.Now().UnixMilli()
	if ms > clock.lastMillis {
		clock.lastMillis = ms
		clock.sequence = 0
	} else { // the same millisecond, or a clock that went backwards
		clock.sequence++
		if clock.sequence > 0x0FFF {
			clock.lastMillis++
			clock.sequence = 0
		}
	}

	return clock.lastMillis, clock.sequence
}

// ValidNode reports whether node is a node [WithNode] accepts: 12 hexadecimal
// digits, with or without separators.
func ValidNode(node string) bool { return parseNode(node) != nil }
