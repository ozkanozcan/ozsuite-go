package querycache

import "time"

// Lifetime says how long a query result stays cached: the argument of
// cacheFor() (a number of seconds or a DateTime) and cacheForever() of the PHP
// package. The zero Lifetime caches nothing.
//
// A duration of zero (or a moment in the past) caches nothing: the query runs
// every time. The PHP package keeps a zero lifetime forever instead, which is
// rarely what anyone means.
type Lifetime struct {
	kind  lifetimeKind
	d     time.Duration
	until time.Time
}

type lifetimeKind uint8

const (
	none lifetimeKind = iota
	forever
	duration
	moment
)

// For keeps a result for d, counted from the moment it is stored.
func For(d time.Duration) Lifetime { return Lifetime{kind: duration, d: d} }

// Seconds keeps a result for n seconds.
func Seconds(n int) Lifetime { return For(time.Duration(n) * time.Second) }

// Minutes keeps a result for n minutes.
func Minutes(n int) Lifetime { return For(time.Duration(n) * time.Minute) }

// Hours keeps a result for n hours.
func Hours(n int) Lifetime { return For(time.Duration(n) * time.Hour) }

// Days keeps a result for n days.
func Days(n int) Lifetime { return For(time.Duration(n) * 24 * time.Hour) }

// Until keeps a result until t.
func Until(t time.Time) Lifetime { return Lifetime{kind: moment, until: t} }

// Forever keeps a result until its tags are flushed.
func Forever() Lifetime { return Lifetime{kind: forever} }

// IsZero reports whether the lifetime is unset.
func (l Lifetime) IsZero() bool { return l.kind == none }

// IsForever reports whether the lifetime is [Forever].
func (l Lifetime) IsForever() bool { return l.kind == forever }

// resolve returns the ttl to store with (zero: forever) and false when the
// result must not be stored at all.
func (l Lifetime) resolve(now time.Time) (time.Duration, bool) {
	switch l.kind {
	case forever:
		return 0, true
	case duration:
		return l.d, l.d > 0
	case moment:
		d := l.until.Sub(now)
		return d, d > 0
	}
	return 0, false
}
