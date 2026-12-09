package webpush

import "crypto/ecdh"

// Encrypt exposes the aes128gcm encryption to the tests.
var Encrypt = encrypt

// FixEntropy makes the client use one ephemeral key and salt for every
// message, so a test can reproduce the RFC 8291 example byte for byte.
func FixEntropy(c *Client, key *ecdh.PrivateKey, salt []byte) {
	c.entropy = func() (*ecdh.PrivateKey, []byte, error) { return key, salt, nil }
}
