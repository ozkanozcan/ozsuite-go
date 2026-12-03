// Package disposableemail finds email addresses that belong to disposable
// (throwaway) email services. It is framework-independent and uses only the
// standard library.
//
// A [Checker] holds a set of disposable domains. The package ships a snapshot
// of the public list maintained at
// https://github.com/disposable/disposable-email-domains (MIT license), which
// [Embedded] and [NewDefault] return. A fresher copy can be fetched with
// [HTTPFetcher] or [FetchAll], kept on disk with [SaveFile] and [LoadFile], and
// adjusted with a whitelist (domains to allow) and a blacklist (extra domains
// to reject).
//
//	checker, err := disposableemail.NewDefault(
//		disposableemail.WithWhitelist("example.org"),
//		disposableemail.WithBlacklist("spam.example"),
//	)
//	if err != nil {
//		return err
//	}
//	checker.IsDisposable("someone@yopmail.com") // true
//
// This is the Go counterpart of the PHP package
// propaganistas/laravel-disposable-email. For Laravel Go (validation rule,
// disposable:update command, scheduler, cache) use the adapter module
// github.com/ozkanozcan/ozsuite-go/laravelgo/disposableemail.
package disposableemail
