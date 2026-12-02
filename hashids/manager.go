package hashids

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
)

// DefaultConnection is the name of the connection used when none is named,
// like "default" in config/hashids.php.
const DefaultConnection = "main"

// ConnectionConfig holds the settings of one named connection: salt, length and
// alphabet, as in config/hashids.php. Ids are identical to PHP's
// new Hashids($salt, $length, $alphabet) for the same three values.
//
// The salt and the alphabet are key material: they are redacted from String,
// GoString and every fmt verb, and never appear in errors.
type ConnectionConfig struct {
	// Salt is the secret salt. Use the PHP application's value to keep its ids.
	Salt string
	// Length is the minimum id length. Zero means no padding.
	Length int
	// Alphabet is a custom alphabet: at least 16 unique characters and no
	// spaces. Empty means [DefaultAlphabet].
	Alphabet string
}

// String describes the settings with the salt and alphabet redacted.
func (c ConnectionConfig) String() string {
	salt := "<redacted>"
	if c.Salt == "" {
		salt = "<unset>"
	}
	alphabet := "<default>"
	if c.Alphabet != "" {
		alphabet = "<redacted>"
	}

	return fmt.Sprintf("hashids.ConnectionConfig{Salt: %s, Length: %d, Alphabet: %s}", salt, c.Length, alphabet)
}

// GoString is like [ConnectionConfig.String], so %#v never prints key material.
func (c ConnectionConfig) GoString() string { return c.String() }

// ManagerConfig names the default connection and every connection.
type ManagerConfig struct {
	// Default is the connection that the [Manager] encode and decode methods
	// use. Empty means [DefaultConnection].
	Default string
	// Connections holds all connections by name.
	Connections map[string]ConnectionConfig
}

// Connection is one configured encoder. It embeds [*Hashids], so Encode,
// EncodeOne, Decode, DecodeOne, EncodeHex and DecodeHex are available directly.
type Connection struct {
	*Hashids
	name string
}

// NewConnection builds a named connection from its settings. The error wraps
// [ErrInvalidConfig] and names the connection, never the salt or alphabet.
func NewConnection(name string, cfg ConnectionConfig) (*Connection, error) {
	h, err := New(cfg.Salt, cfg.Length, cfg.Alphabet)
	if err != nil {
		return nil, fmt.Errorf("connection %q: %w", name, err)
	}

	return &Connection{Hashids: h, name: name}, nil
}

// Name returns the connection name.
func (c *Connection) Name() string { return c.name }

// String describes the connection without key material.
func (c *Connection) String() string {
	return "hashids.Connection{Name: " + strconv.Quote(c.name) + ", MinLength: " + strconv.Itoa(c.minLength) + "}"
}

// GoString is like [Connection.String].
func (c *Connection) GoString() string { return c.String() }

// Manager holds named connections plus the default one, the counterpart of
// HashidsManager in vinkla/laravel-hashids. It is immutable and safe for
// concurrent use.
type Manager struct {
	def         *Connection
	connections map[string]*Connection
}

// NewManager builds every connection up front, so a bad alphabet fails at
// startup instead of at the first request. The error wraps [ErrInvalidConfig]
// for an invalid connection and [ErrUnknownConnection] when the default names
// none.
func NewManager(cfg ManagerConfig) (*Manager, error) {
	connections := make(map[string]*Connection, len(cfg.Connections))
	for _, name := range sortedNames(cfg.Connections) {
		c, err := NewConnection(name, cfg.Connections[name])
		if err != nil {
			return nil, err
		}
		connections[name] = c
	}

	def := cfg.Default
	if def == "" {
		def = DefaultConnection
	}
	d, ok := connections[def]
	if !ok {
		return nil, fmt.Errorf("%w: default connection %q", ErrUnknownConnection, def)
	}

	return &Manager{def: d, connections: connections}, nil
}

// Connection returns a named connection, like Hashids::connection('name') in
// PHP. The error wraps [ErrUnknownConnection]. An empty name means the default
// connection.
func (m *Manager) Connection(name string) (*Connection, error) {
	if name == "" {
		return m.def, nil
	}
	c, ok := m.connections[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownConnection, name)
	}

	return c, nil
}

// Default returns the default connection.
func (m *Manager) Default() *Connection { return m.def }

// Names returns every connection name, sorted.
func (m *Manager) Names() []string {
	names := make([]string, 0, len(m.connections))
	for name := range m.connections {
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

// Encode encodes numbers on the default connection.
func (m *Manager) Encode(numbers []uint64) (string, error) { return m.def.Encode(numbers) }

// EncodeOne encodes one number on the default connection.
func (m *Manager) EncodeOne(number uint64) string { return m.def.EncodeOne(number) }

// Decode decodes an id on the default connection.
func (m *Manager) Decode(id string) ([]uint64, error) { return m.def.Decode(id) }

// DecodeOne decodes an id that holds one number on the default connection.
func (m *Manager) DecodeOne(id string) (uint64, error) { return m.def.DecodeOne(id) }

// EncodeHex encodes a hexadecimal string on the default connection.
func (m *Manager) EncodeHex(hex string) (string, error) { return m.def.EncodeHex(hex) }

// DecodeHex decodes a hexadecimal id on the default connection.
func (m *Manager) DecodeHex(id string) (string, error) { return m.def.DecodeHex(id) }

func sortedNames(m map[string]ConnectionConfig) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}
