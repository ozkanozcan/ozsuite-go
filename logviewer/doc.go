// Package logviewer reads, parses and manages application log files, and
// renders them as an HTML page. It uses only the standard library.
//
// It is the Go counterpart of rap2hpoutre/laravel-log-viewer. [Viewer] lists
// the log files of one directory (recursively), parses them into [Entry]
// values (level, date, environment, message, stack), and can download-path,
// empty or delete them with strict path checks. [ParseEntries] understands the
// classic Laravel line, the slog text line and JSON lines, so it reads both the
// files of a PHP Laravel application and the daily files of Laravel Go.
// [RenderPage] turns the result into a self-contained HTML page.
//
//	v, err := logviewer.New(logviewer.Config{Dir: "storage/logs"})
//	files, _ := v.Files()
//	log, err := v.Read(files[0].Path)       // newest entries first
//	page := logviewer.Select(log.Entries, logviewer.Query{Level: "error", PerPage: 20})
//
// For Laravel Go use the adapter module github.com/ozkanozcan/ozsuite-go/laravelgo/logviewer,
// which adds the guarded route. This is a community package, not an official
// Laravel package.
package logviewer
