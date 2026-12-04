package browserdetect

import (
	"sync"
	"time"

	"github.com/ua-parser/uap-go/uaparser"
)

// Default settings, the defaults of the PHP package's config/browser-detect.php.
const (
	// DefaultCacheInterval is how long a cached result is kept (cache.interval).
	DefaultCacheInterval = 10080 * time.Second
	// DefaultCacheMaxEntries is the cache capacity. The PHP cache is unbounded;
	// a long running process must not let random User-Agents grow it forever.
	DefaultCacheMaxEntries = 10000
	// DefaultMaxHeaderLength is the byte length where the User-Agent is cut off
	// (security.max-header-length).
	DefaultMaxHeaderLength = 2048
)

// Config says how a [Parser] behaves. The zero value is not useful: start from
// [DefaultConfig] or pass [Option] values to [New].
type Config struct {
	// Cache keeps parsed results in memory.
	Cache bool
	// CacheInterval is how long a result stays cached.
	CacheInterval time.Duration
	// CacheMaxEntries is how many results the cache holds before it makes room.
	CacheMaxEntries int
	// MaxHeaderLength is the byte length where the User-Agent is cut off.
	MaxHeaderLength int
}

// DefaultConfig returns the defaults of the PHP package.
func DefaultConfig() Config {
	return Config{
		Cache:           true,
		CacheInterval:   DefaultCacheInterval,
		CacheMaxEntries: DefaultCacheMaxEntries,
		MaxHeaderLength: DefaultMaxHeaderLength,
	}
}

// Option changes the configuration of [New].
type Option func(*Config)

// WithCache turns the result cache on or off. It is on by default.
func WithCache(enabled bool) Option { return func(c *Config) { c.Cache = enabled } }

// WithCacheInterval sets how long a result is cached (cache.interval).
func WithCacheInterval(interval time.Duration) Option {
	return func(c *Config) { c.CacheInterval = interval }
}

// WithCacheMaxEntries sets the cache capacity.
func WithCacheMaxEntries(entries int) Option { return func(c *Config) { c.CacheMaxEntries = entries } }

// WithMaxHeaderLength sets the byte length where the User-Agent is cut off
// (security.max-header-length).
func WithMaxHeaderLength(bytes int) Option { return func(c *Config) { c.MaxHeaderLength = bytes } }

// WithConfig replaces the whole configuration.
func WithConfig(config Config) Option { return func(c *Config) { *c = config } }

type entry struct {
	expires time.Time
	result  *Detection
}

// Parser detects browser, platform, engine and device from a User-Agent. It is
// safe for concurrent use. A User-Agent is parsed once; the result is kept in
// memory for the configured interval (the PHP package's runtime cache and
// cache.interval).
type Parser struct {
	uap     *uaparser.Parser
	config  Config
	mu      sync.Mutex
	entries map[string]entry
}

// New returns a parser. It returns an error only when the bundled detection
// data cannot be loaded, which is a packaging bug.
func New(options ...Option) (*Parser, error) {
	engine, err := uap()
	if err != nil {
		return nil, err
	}

	config := DefaultConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	return &Parser{uap: engine, config: config, entries: make(map[string]entry)}, nil
}

// Config returns the applied configuration.
func (p *Parser) Config() Config { return p.config }

// Parse parses a User-Agent. The agent is cut at MaxHeaderLength bytes first.
// Parsing never fails. The returned value is shared, so do not modify it.
func (p *Parser) Parse(agent string) *Detection {
	agent = truncate(agent, p.config.MaxHeaderLength)

	if !p.config.Cache || p.config.CacheMaxEntries <= 0 {
		return analyze(p.uap, agent)
	}

	now := time.Now()

	p.mu.Lock()
	found, ok := p.entries[agent]
	p.mu.Unlock()

	if ok && found.expires.After(now) {
		return found.result
	}

	// Parse outside the lock: a slow first parse must not block other requests.
	result := analyze(p.uap, agent)

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.entries) >= p.config.CacheMaxEntries {
		for key, e := range p.entries {
			if !e.expires.After(now) {
				delete(p.entries, key)
			}
		}

		if len(p.entries) >= p.config.CacheMaxEntries {
			clear(p.entries)
		}
	}

	p.entries[agent] = entry{expires: now.Add(p.config.CacheInterval), result: result}

	return result
}

// ClearCache forgets every cached result.
func (p *Parser) ClearCache() {
	p.mu.Lock()
	defer p.mu.Unlock()

	clear(p.entries)
}

// Cached returns how many results are cached right now, expired ones included.
func (p *Parser) Cached() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return len(p.entries)
}

// truncate cuts a string at max bytes without splitting a character.
func truncate(agent string, limit int) string {
	if limit < 0 || len(agent) <= limit {
		return agent
	}

	end := limit
	for end > 0 && !isRuneStart(agent[end]) {
		end--
	}

	return agent[:end]
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

var (
	defaultOnce   sync.Once
	defaultParser *Parser
	defaultErr    error
)

// Parse parses a User-Agent with a shared parser that has the default
// configuration. It is the standalone mode of the PHP package.
func Parse(agent string) (*Detection, error) {
	defaultOnce.Do(func() { defaultParser, defaultErr = New() })
	if defaultErr != nil {
		return nil, defaultErr
	}

	return defaultParser.Parse(agent), nil
}
