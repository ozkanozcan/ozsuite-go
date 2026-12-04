// Package avatar makes initials avatars from names and email addresses as
// PNG, SVG or a Gravatar URL. It is the framework-independent core of the
// Laravel Go adapter laravelgo/avatar and the Go counterpart of the PHP package
// laravolt/avatar (created by Bayu Hendra Winata and the Laravolt
// contributors, MIT licensed). This package is a community package, not an
// official Laravel package.
//
//	a := avatar.New(avatar.DefaultConfig()).Create("Joko Widodo")
//
//	a.Initials()   // "JW"
//	a.SVG()        // <svg ...>
//	a.Base64()     // data:image/png;base64,...
//	a.Gravatar()   // https://www.gravatar.com/avatar/<sha256>?s=100
//	a.Save("joko.png")
//
// An Avatar is an immutable value: every With method returns a copy. Create
// picks the theme, colors and font from the name (the sum of its bytes modulo
// the number of choices, the rule of laravolt/avatar), so a user always gets
// the same avatar; call the With methods after Create.
//
// PNG output is drawn without a graphics library, using the bundled Open Sans
// Bold subset (SIL OFL 1.1; Latin, Latin Extended, Greek, Cyrillic). Give
// WithFont a font file for other scripts.
package avatar
