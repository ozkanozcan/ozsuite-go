package flash

import "errors"

// ErrUnknownStyle means a style name is not bootstrap3 or bootstrap5.
var ErrUnknownStyle = errors.New("flash: unknown style")
