package localization

import "errors"

var (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = errors.New("localization: invalid config")
	// ErrNoSupportedLocales means Config.Locales is empty.
	ErrNoSupportedLocales = errors.New("localization: supported locales are not defined")
	// ErrUnsupportedLocale means a locale is not in the list of supported locales.
	ErrUnsupportedLocale = errors.New("localization: locale is not in the list of supported locales")
)
