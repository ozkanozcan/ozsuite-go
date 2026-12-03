package disposableemail

import (
	"sync"

	core "github.com/ozkanozcan/ozsuite-go/disposableemail"
)

var (
	fallbackOnce    sync.Once
	fallbackChecker *Checker
)

// fallback is the checker the rule uses without the package installed: the
// bundled list with default settings. If the bundled list cannot be read it is
// an empty checker, so validation never panics.
func fallback() *Checker {
	fallbackOnce.Do(func() {
		c, err := core.NewDefault()
		if err != nil {
			c = core.New(nil)
		}
		fallbackChecker = c
	})

	return fallbackChecker
}
