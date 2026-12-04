package captcha

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"html"
	"sort"
	"strings"
	"sync"
	"time"
)

// Answer is the stored form of a captcha answer: a salted SHA-256 digest,
// never the answer itself. It is what a session or cache holds between issuing
// an image and checking the visitor's input. It marshals to JSON.
type Answer struct {
	Salt      string `json:"salt"`
	Hash      string `json:"hash"`
	Sensitive bool   `json:"sensitive"`
}

// NewAnswer hashes answer. A case insensitive answer is lowercased first.
func NewAnswer(answer string, sensitive bool) Answer {
	salt := RandomString(16)

	return Answer{Salt: salt, Hash: digest(salt, normalize(answer, sensitive)), Sensitive: sensitive}
}

// Verify reports whether input matches. Surrounding spaces are ignored, and so
// is the case unless the answer is sensitive. The comparison is constant time.
func (a Answer) Verify(input string) bool {
	if a.Hash == "" {
		return false
	}
	candidate := digest(a.Salt, normalize(input, a.Sensitive))

	return subtle.ConstantTimeCompare([]byte(candidate), []byte(a.Hash)) == 1
}

// String hides the digest.
func (a Answer) String() string { return fmt.Sprintf("Answer{sensitive: %t}", a.Sensitive) }

// GoString hides the digest.
func (a Answer) GoString() string { return a.String() }

func normalize(text string, sensitive bool) string {
	text = strings.TrimSpace(text)
	if sensitive {
		return text
	}

	return strings.ToLower(text)
}

func digest(salt, text string) string {
	sum := sha256.Sum256([]byte(salt + "\x00" + text))

	return hex.EncodeToString(sum[:])
}

const keyChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// RandomString returns n random letters and digits from the operating system's
// random number generator, for keys and salts.
func RandomString(n int) string {
	var buf [1]byte
	out := make([]byte, 0, n)
	for len(out) < n {
		if _, err := rand.Read(buf[:]); err != nil {
			panic("captcha: the system random number generator failed: " + err.Error())
		}
		// 248 is the largest multiple of 62 below 256: reject the rest to avoid bias.
		if buf[0] < 248 {
			out = append(out, keyChars[int(buf[0])%len(keyChars)])
		}
	}

	return string(out)
}

// cryptoSource is a math/rand/v2 source backed by crypto/rand.
type cryptoSource struct{}

func (cryptoSource) Uint64() uint64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("captcha: the system random number generator failed: " + err.Error())
	}

	return binary.LittleEndian.Uint64(b[:])
}

// WithCacheBuster appends a random query string so browsers do not cache the
// image, like mews/captcha's src().
func WithCacheBuster(url string) string {
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}

	return url + sep + RandomString(8)
}

// ImgTag returns an <img> tag for a captcha URL. Attribute values are escaped
// and a src attribute is ignored, like mews/captcha's img(). Attributes with
// names that are not plain names are skipped. They are written in name order.
func ImgTag(src string, attrs map[string]string) string {
	var b strings.Builder
	b.WriteString(`<img src="` + html.EscapeString(src) + `"`)

	names := make([]string, 0, len(attrs))
	for name := range attrs {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		if name == "" || strings.EqualFold(name, "src") || !plainName(name) {
			continue
		}
		b.WriteString(` ` + name + `="` + html.EscapeString(attrs[name]) + `"`)
	}
	b.WriteString(">")

	return b.String()
}

func plainName(name string) bool {
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == ':') {
			return false
		}
	}

	return true
}

// Issued is an image issued by a MemoryStore, what an API response carries.
type Issued struct {
	// Key is what the client sends back with its answer.
	Key string
	// Sensitive reports whether the case of the answer matters.
	Sensitive bool
	// Image is the encoded image.
	Image []byte
	// Format is the encoding of Image.
	Format ImageFormat
	// ExpiresIn is how long the key stays valid.
	ExpiresIn time.Duration
}

// DataURI returns the image as a data: URI, the img field of mews/captcha's API response.
func (i Issued) DataURI() string { return dataURI(i.Format, i.Image) }

// MemoryStore keeps issued captchas in process memory, for applications
// without the Laravel Go adapter. It plays the role of mews/captcha's API
// mode. A key works once, whether the answer is right or not, and expires with
// the preset's Expire. Use a shared store for several processes.
type MemoryStore struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
	now     func() time.Time
}

type memoryEntry struct {
	answer  Answer
	expires time.Time
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{entries: map[string]memoryEntry{}, now: time.Now}
}

// Issue generates an image for the preset and remembers its answer under a new key.
func (s *MemoryStore) Issue(c *ImageCaptcha, preset string) (Issued, error) {
	g, err := c.Generate(preset)
	if err != nil {
		return Issued{}, err
	}

	return s.Store(g), nil
}

// Store remembers the answer of an already generated image under a new key.
func (s *MemoryStore) Store(g *Generated) Issued {
	key := RandomString(40)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for k, e := range s.entries {
		if !e.expires.After(now) {
			delete(s.entries, k)
		}
	}
	s.entries[key] = memoryEntry{answer: g.Answer, expires: now.Add(g.ExpiresIn)}

	return Issued{Key: key, Sensitive: g.Answer.Sensitive, Image: g.Image, Format: g.Format, ExpiresIn: g.ExpiresIn}
}

// Check reports whether answer is right for key. The key is consumed either way.
func (s *MemoryStore) Check(key, answer string) bool {
	s.mu.Lock()
	e, ok := s.entries[key]
	delete(s.entries, key)
	now := s.now()
	s.mu.Unlock()

	return ok && e.expires.After(now) && e.answer.Verify(answer)
}

// Len returns the number of captchas waiting for an answer, expired ones
// included until the next Issue.
func (s *MemoryStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.entries)
}
