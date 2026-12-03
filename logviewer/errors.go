package logviewer

import "errors"

var (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = errors.New("logviewer: invalid configuration")
	// ErrInvalidPath means a file or folder name that is empty, absolute, or
	// tries to leave the log directory (for example with "..").
	ErrInvalidPath = errors.New("logviewer: invalid path")
	// ErrNotFound means the file or folder does not exist in the log directory,
	// or is not a log file (wrong name pattern, a link out of the directory).
	ErrNotFound = errors.New("logviewer: no such log file")
	// ErrFileTooLarge means the file is larger than Config.MaxFileSize, so it
	// is not read into memory. It can still be downloaded.
	ErrFileTooLarge = errors.New("logviewer: log file is too large to display")
)
