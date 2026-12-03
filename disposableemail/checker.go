package disposableemail

import (
	"context"
	"net"
	"sort"
	"strings"
	"sync"
)

// MXResolver returns the mail exchanger host names of a domain. The default
// resolver uses the system DNS. A lookup error counts as "no MX hosts", so
// validation never fails because DNS is down.
type MXResolver func(ctx context.Context, domain string) ([]string, error)

// maxMXCache bounds the memoized MX lookups so a stream of random domains
// cannot grow the checker without limit.
const maxMXCache = 10000

// Checker decides whether an email address belongs to a disposable service.
// It is safe for concurrent use.
type Checker struct {
	domains           map[string]struct{}
	whitelist         map[string]struct{}
	includeSubdomains bool
	resolver          MXResolver

	mu      sync.Mutex
	mxCache map[string][]string
}

// Option customizes [New].
type Option func(*settings)

type settings struct {
	whitelist         []string
	blacklist         []string
	includeSubdomains bool
	resolver          MXResolver
}

// WithWhitelist allows the given domains: they are removed from the list, and
// an email on exactly such a domain is never reported as disposable. Entries
// are exact domains such as "example.org", without "@".
func WithWhitelist(domains ...string) Option {
	return func(s *settings) { s.whitelist = append(s.whitelist, domains...) }
}

// WithBlacklist rejects the given domains in addition to the list. A domain
// that is also whitelisted stays allowed.
func WithBlacklist(domains ...string) Option {
	return func(s *settings) { s.blacklist = append(s.blacklist, domains...) }
}

// WithIncludeSubdomains also rejects subdomains of listed domains, for example
// "temp.abc.com" when "abc.com" is listed. The default is exact matching of the
// email's domain.
func WithIncludeSubdomains(include bool) Option {
	return func(s *settings) { s.includeSubdomains = include }
}

// WithMXResolver replaces the DNS lookup used by [Checker.Check] with checkMX.
func WithMXResolver(r MXResolver) Option {
	return func(s *settings) { s.resolver = r }
}

// New builds a checker from a domain list. The list is normalized, so entries
// may use any case. The whitelist is removed from it and the blacklist added.
func New(domains []string, opts ...Option) *Checker {
	var s settings
	for _, o := range opts {
		o(&s)
	}
	c := &Checker{
		domains:           make(map[string]struct{}, len(domains)+len(s.blacklist)),
		whitelist:         make(map[string]struct{}, len(s.whitelist)),
		includeSubdomains: s.includeSubdomains,
		resolver:          s.resolver,
		mxCache:           map[string][]string{},
	}
	if c.resolver == nil {
		c.resolver = lookupMX
	}
	for _, d := range s.whitelist {
		if d = normalizeDomain(d); d != "" {
			c.whitelist[d] = struct{}{}
		}
	}
	for _, d := range domains {
		c.add(d)
	}
	for _, d := range s.blacklist {
		c.add(d)
	}

	return c
}

// NewDefault builds a checker from the bundled list ([Embedded]).
func NewDefault(opts ...Option) (*Checker, error) {
	list, err := Embedded()
	if err != nil {
		return nil, err
	}

	return New(list, opts...), nil
}

func (c *Checker) add(d string) {
	d = normalizeDomain(d)
	if d == "" {
		return
	}
	if _, allowed := c.whitelist[d]; allowed {
		return
	}
	c.domains[d] = struct{}{}
}

// Len returns the number of disposable domains after the whitelist and
// blacklist were applied.
func (c *Checker) Len() int { return len(c.domains) }

// Domains returns the disposable domains, sorted. It is a copy.
func (c *Checker) Domains() []string {
	out := make([]string, 0, len(c.domains))
	for d := range c.domains {
		out = append(out, d)
	}
	sort.Strings(out)

	return out
}

// Contains reports whether domain is exactly one of the disposable domains.
func (c *Checker) Contains(domain string) bool {
	_, ok := c.domains[normalizeDomain(domain)]

	return ok
}

// IncludesSubdomains reports whether subdomains of listed domains count.
func (c *Checker) IncludesSubdomains() bool { return c.includeSubdomains }

// IsDisposable reports whether the domain of the email address is a disposable
// service. A value without a domain is not disposable: this check does not
// validate the address, so combine it with an email validation.
func (c *Checker) IsDisposable(email string) bool {
	domain := DomainOf(email)
	if domain == "" {
		return false
	}

	return c.match(domain, c.includeSubdomains)
}

// IsNotDisposable is the negation of [Checker.IsDisposable].
func (c *Checker) IsNotDisposable(email string) bool { return !c.IsDisposable(email) }

// IsIndisposable is an alias of [Checker.IsNotDisposable].
func (c *Checker) IsIndisposable(email string) bool { return c.IsNotDisposable(email) }

// Check is [Checker.IsDisposable] with optional MX inspection. With checkMX the
// mail exchangers of the email's domain are looked up too, and the address is
// disposable when one of them is a listed domain or a subdomain of one (for
// example "mail.mailinator.com" for a listed "mailinator.com"), whatever the
// subdomain setting. Disposable services rotate their public domains but keep
// their mail servers, so this catches domains that are not listed yet. It does
// a live DNS lookup, memoized per domain; lookup errors count as no hosts.
func (c *Checker) Check(ctx context.Context, email string, checkMX bool) bool {
	domain := DomainOf(email)
	if domain == "" {
		return false
	}
	if c.match(domain, c.includeSubdomains) {
		return true
	}
	if !checkMX {
		return false
	}
	for _, target := range c.mxTargets(ctx, domain) {
		if target != domain && c.match(target, true) {
			return true
		}
	}

	return false
}

// match reports whether domain is listed, or, with subdomains, a subdomain of a
// listed domain. A whitelisted domain is never a match.
func (c *Checker) match(domain string, subdomains bool) bool {
	if _, allowed := c.whitelist[domain]; allowed {
		return false
	}
	if _, ok := c.domains[domain]; ok {
		return true
	}
	if !subdomains {
		return false
	}
	// Walk up the label boundaries: "a.b.example.com" -> "b.example.com" ...
	for rest := domain; ; {
		_, parent, found := strings.Cut(rest, ".")
		if !found || parent == "" {
			return false
		}
		if _, ok := c.domains[parent]; ok {
			return true
		}
		rest = parent
	}
}

func (c *Checker) mxTargets(ctx context.Context, domain string) []string {
	c.mu.Lock()
	cached, ok := c.mxCache[domain]
	c.mu.Unlock()
	if ok {
		return cached
	}

	hosts, err := c.resolver(ctx, domain)
	if err != nil {
		// Do not memoize a failed lookup: a retry may succeed.
		return nil
	}
	seen := map[string]struct{}{}
	targets := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if h = normalizeDomain(h); h == "" {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		targets = append(targets, h)
	}

	c.mu.Lock()
	if len(c.mxCache) >= maxMXCache {
		clear(c.mxCache)
	}
	c.mxCache[domain] = targets
	c.mu.Unlock()

	return targets
}

func lookupMX(ctx context.Context, domain string) ([]string, error) {
	records, err := net.DefaultResolver.LookupMX(ctx, domain)
	if err != nil && len(records) == 0 {
		return nil, err
	}
	hosts := make([]string, 0, len(records))
	for _, r := range records {
		hosts = append(hosts, r.Host)
	}

	return hosts, nil
}
