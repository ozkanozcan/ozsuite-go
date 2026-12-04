package lighthouse

import (
	"context"
	"fmt"
	"math"
	"net"
	"sync"
	"time"

	"github.com/vektah/gqlparser/v2/ast"
)

// @throttle limits how often a client may resolve a field: maxAttempts per decayMinutes, counted
// per signed-in user (its id attribute) or per client IP, or by the limits of a named rate limiter
// (Builder.RateLimiter). The counters live in the Server's memory.
func init() {
	register(&directive{
		name: "throttle",
		sdl: `"Limit the rate of access to the field."
directive @throttle(name: String, maxAttempts: Int = 60, decayMinutes: Float = 1.0, prefix: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			reference := b.plan.reference()
			prefix := dirStringOr(d, "prefix", "")
			var named RateLimiterFunc
			if name, ok := dirString(d, "name"); ok {
				fn, found := lookupByName(b.s.rateLimiters, name)
				if !found {
					return b.errorf("no rate limiter [%s] is registered for @throttle", name)
				}
				named = fn
			}
			attempts, ok := dirInt(d, "maxAttempts")
			if !ok {
				attempts = 60
			}
			minutes := 1.0
			if f, ok := toFloat64(dirArg(d, "decayMinutes")); ok {
				minutes = f
			}
			decay := time.Duration(minutes * float64(time.Minute))
			b.guard(func(c *fieldCall, next resolveFunc) ([]any, []error) {
				var limits []RateLimit
				if named != nil {
					limits = named(c.ctx)
				} else {
					limits = []RateLimit{{Key: clientKey(c.ctx), MaxAttempts: attempts, Decay: decay}}
				}
				for _, limit := range limits {
					key := prefix + "|" + reference + "|" + limit.Key
					if !c.e.s.limiter.hit(key, limit.MaxAttempts, limit.Decay) {
						return c.fail(&ClientError{Message: fmt.Sprintf("Rate limit for %s exceeded. Try again later.", reference)})
					}
				}
				return next(c)
			})
			return nil
		},
	})
}

// clientKey identifies the client of a request: the signed-in user's id, else the remote IP.
func clientKey(ctx context.Context) string {
	if user, err := CurrentUser(ctx); err == nil && !isNil(user) {
		if id, ok := attribute(user, "id"); ok {
			if key, ok := keyOf(id); ok {
				return "user:" + key
			}
		}
	}
	if r := HTTPRequest(ctx); r != nil {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		return "ip:" + host
	}
	return "guest"
}

// rateLimiter counts attempts per key in fixed windows.
type rateLimiter struct {
	mu      sync.Mutex
	windows map[string]*rateWindow
	now     func() time.Time
}

type rateWindow struct {
	count int
	reset time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{windows: map[string]*rateWindow{}, now: time.Now}
}

// hit records an attempt and reports whether it is within the limit.
func (l *rateLimiter) hit(key string, max int, decay time.Duration) bool {
	if max <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w := l.windows[key]
	if w == nil || !now.Before(w.reset) {
		if len(l.windows) > 10000 {
			for k, old := range l.windows {
				if !now.Before(old.reset) {
					delete(l.windows, k)
				}
			}
		}
		w = &rateWindow{reset: now.Add(time.Duration(math.Max(float64(decay), float64(time.Second))))}
		l.windows[key] = w
	}
	if w.count >= max {
		return false
	}
	w.count++
	return true
}
