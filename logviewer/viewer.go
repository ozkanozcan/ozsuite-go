package logviewer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// DefaultMaxFileSize is the largest file the viewer reads into memory (50 MiB,
// the limit of the original package).
const DefaultMaxFileSize int64 = 52428800

// DefaultPattern is the file name pattern of the log files.
const DefaultPattern = "*.log"

// Config configures a [Viewer].
type Config struct {
	// Dir is the directory that holds the log files, such as storage/logs. The
	// viewer never reads, lists or changes anything outside it. It does not
	// have to exist yet: a missing directory has no files.
	Dir string
	// Pattern selects the log files by name: one or more comma-separated
	// path.Match patterns, such as "*.log" (the default) or "*.log,*.txt". The
	// match is case-insensitive and looks at the file name only.
	Pattern string
	// MaxFileSize is the largest file that Read loads. Zero means
	// [DefaultMaxFileSize], a negative value means no limit.
	MaxFileSize int64
}

// File describes one log file.
type File struct {
	// Path is the file's path relative to the log directory, with "/"
	// separators. It is the name to pass to Read, Download, Clean and Delete.
	Path string
	// Name is the base name of the file.
	Name string
	// Folder is the directory of the file relative to the log directory, "" for
	// the top level.
	Folder string
	// Size is the size in bytes.
	Size int64
	// ModTime is the time of the last write.
	ModTime time.Time
}

// Log is a file read and parsed.
type Log struct {
	// File is the file that was read.
	File File
	// Entries are the entries, newest first.
	Entries []Entry
	// Plain reports a file with no recognizable entries: every line is an
	// entry without a level.
	Plain bool
}

// Viewer lists, reads and manages the log files of one directory. It holds no
// state beyond its configuration, so one Viewer is safe for concurrent use.
type Viewer struct {
	dir      string
	patterns []string
	max      int64
}

// New returns a Viewer. It returns an error that wraps [ErrInvalidConfig] when
// Dir is empty or a pattern is malformed.
func New(cfg Config) (*Viewer, error) {
	if strings.TrimSpace(cfg.Dir) == "" {
		return nil, fmt.Errorf("%w: Dir is empty", ErrInvalidConfig)
	}
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, fmt.Errorf("%w: Dir: %w", ErrInvalidConfig, err)
	}

	pattern := cfg.Pattern
	if strings.TrimSpace(pattern) == "" {
		pattern = DefaultPattern
	}
	var patterns []string
	for p := range strings.SplitSeq(pattern, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p == "" {
			continue
		}
		if _, err := path.Match(p, ""); err != nil {
			return nil, fmt.Errorf("%w: Pattern %q: %w", ErrInvalidConfig, p, err)
		}
		patterns = append(patterns, p)
	}
	if len(patterns) == 0 {
		return nil, fmt.Errorf("%w: Pattern is empty", ErrInvalidConfig)
	}

	limit := cfg.MaxFileSize
	if limit == 0 {
		limit = DefaultMaxFileSize
	}

	return &Viewer{dir: dir, patterns: patterns, max: limit}, nil
}

// Dir returns the absolute log directory.
func (v *Viewer) Dir() string { return v.dir }

// MaxFileSize returns the largest file Read loads, or a negative number for no limit.
func (v *Viewer) MaxFileSize() int64 { return v.max }

func (v *Viewer) matches(name string) bool {
	name = strings.ToLower(name)
	for _, p := range v.patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}

	return false
}

// Files lists the log files below the log directory, subfolders included,
// sorted by path in descending order, so the newest daily file ("laravel-2026-
// 12-03.log") comes first. Only regular files whose name matches the pattern
// are listed; links are skipped. A missing directory has no files.
func (v *Viewer) Files() ([]File, error) {
	return v.files("")
}

// FolderFiles lists the log files of one subfolder (and below it), like Files.
func (v *Viewer) FolderFiles(folder string) ([]File, error) {
	if folder != "" {
		if _, err := v.resolveDir(folder); err != nil {
			return nil, err
		}
	}

	return v.files(folder)
}

func (v *Viewer) files(folder string) ([]File, error) {
	root := v.dir
	if folder != "" {
		root = filepath.Join(v.dir, filepath.FromSlash(folder))
	}
	var files []File
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == root {
				return fs.SkipAll
			}

			return err
		}
		if !d.Type().IsRegular() || !v.matches(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil // vanished between listing and stat
		}
		rel, err := filepath.Rel(v.dir, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		files = append(files, File{Path: rel, Name: d.Name(), Folder: dirOf(rel), Size: info.Size(), ModTime: info.ModTime()})

		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(b.Path, a.Path) })

	return files, nil
}

func dirOf(rel string) string {
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		return rel[:i]
	}

	return ""
}

// Folders lists the subfolders of the log directory, as relative paths with
// "/" separators, sorted by name. Hidden-folder and link handling matches Files:
// links are not followed.
func (v *Viewer) Folders() ([]string, error) {
	var folders []string
	err := filepath.WalkDir(v.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == v.dir {
				return fs.SkipAll
			}

			return err
		}
		if d.IsDir() && p != v.dir {
			if rel, err := filepath.Rel(v.dir, p); err == nil {
				folders = append(folders, filepath.ToSlash(rel))
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(folders)

	return folders, nil
}

// Node is a folder in the tree returned by [Viewer.Tree]: its files and
// subfolders.
type Node struct {
	// Path is the folder relative to the log directory, "" for the root.
	Path string
	// Name is the base name of the folder, "" for the root.
	Name string
	// Files are the log files directly in this folder, newest name first.
	Files []File
	// Folders are the subfolders, sorted by name.
	Folders []*Node
}

// Tree returns the log directory as a tree of folders and files, the Go
// counterpart of the original foldersAndFiles.
func (v *Viewer) Tree() (*Node, error) {
	files, err := v.Files()
	if err != nil {
		return nil, err
	}
	folders, err := v.Folders()
	if err != nil {
		return nil, err
	}
	root := &Node{}
	nodes := map[string]*Node{"": root}
	for _, f := range folders {
		n := &Node{Path: f, Name: path.Base(f)}
		nodes[f] = n
		parent := nodes[dirOf(f)] // folders are sorted, so the parent exists
		parent.Folders = append(parent.Folders, n)
	}
	for _, f := range files {
		if n := nodes[f.Folder]; n != nil {
			n.Files = append(n.Files, f)
		}
	}

	return root, nil
}

// Resolve checks a log file name and returns its absolute path. The name is a
// path relative to the log directory with "/" separators. It must be a regular
// file that matches the pattern and lies inside the log directory once links
// are resolved. [ErrInvalidPath] is returned for an empty or absolute name, a
// ".." segment or a backslash; [ErrNotFound] for anything else that is not a
// log file.
func (v *Viewer) Resolve(name string) (string, error) {
	abs, err := v.lexical(name)
	if err != nil {
		return "", err
	}
	if !v.matches(filepath.Base(abs)) {
		return "", ErrNotFound
	}
	real, err := v.inside(abs)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return "", ErrNotFound
	}

	return real, nil
}

func (v *Viewer) resolveDir(folder string) (string, error) {
	abs, err := v.lexical(folder)
	if err != nil {
		return "", err
	}
	real, err := v.inside(abs)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(real); err != nil || !info.IsDir() {
		return "", ErrNotFound
	}

	return real, nil
}

// lexical validates name without touching the disk and joins it onto the directory.
func (v *Viewer) lexical(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\x00\\") || strings.HasPrefix(name, "/") || filepath.IsAbs(name) {
		return "", ErrInvalidPath
	}
	for seg := range strings.SplitSeq(name, "/") {
		if seg == ".." {
			return "", ErrInvalidPath
		}
	}

	return filepath.Join(v.dir, filepath.FromSlash(path.Clean(name))), nil
}

// inside resolves links and reports ErrNotFound unless the result is inside the directory.
func (v *Viewer) inside(abs string) (string, error) {
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", ErrNotFound
	}
	root, err := filepath.EvalSymlinks(v.dir)
	if err != nil {
		return "", ErrNotFound
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrNotFound
	}

	return real, nil
}

// Stat returns the description of one log file.
func (v *Viewer) Stat(name string) (File, error) {
	real, err := v.Resolve(name)
	if err != nil {
		return File{}, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return File{}, ErrNotFound
	}
	rel := path.Clean(name)

	return File{Path: rel, Name: path.Base(rel), Folder: dirOf(rel), Size: info.Size(), ModTime: info.ModTime()}, nil
}

// Read parses one log file. The entries come newest first. A file larger than
// the size limit gives [ErrFileTooLarge] together with the File, so the caller
// can still offer the download.
func (v *Viewer) Read(name string) (*Log, error) {
	real, err := v.Resolve(name)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, fmt.Errorf("logviewer: open %s: %w", name, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("logviewer: stat %s: %w", name, err)
	}
	rel := path.Clean(name)
	file := File{Path: rel, Name: path.Base(rel), Folder: dirOf(rel), Size: info.Size(), ModTime: info.ModTime()}
	if v.max >= 0 && info.Size() > v.max {
		return &Log{File: file}, ErrFileTooLarge
	}

	entries, err := ParseEntries(f)
	if err != nil {
		return nil, fmt.Errorf("logviewer: read %s: %w", name, err)
	}
	log := &Log{File: file, Plain: len(entries) > 0 && entries[0].Format == FormatPlain}
	slices.Reverse(entries)
	log.Entries = entries

	return log, nil
}

// Clean empties a log file but keeps it, like "truncate" does.
func (v *Viewer) Clean(name string) error {
	real, err := v.Resolve(name)
	if err != nil {
		return err
	}

	return os.Truncate(real, 0)
}

// Delete removes one log file.
func (v *Viewer) Delete(name string) error {
	real, err := v.Resolve(name)
	if err != nil {
		return err
	}

	return os.Remove(real)
}

// DeleteAll removes every log file of a subfolder (and below it), or of the
// whole log directory when folder is empty, and returns how many it removed.
func (v *Viewer) DeleteAll(folder string) (int, error) {
	files, err := v.FolderFiles(folder)
	if err != nil {
		return 0, err
	}
	var removed int
	for _, f := range files {
		if err := v.Delete(f.Path); err != nil {
			if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrNotFound) {
				continue
			}

			return removed, err
		}
		removed++
	}

	return removed, nil
}

// Query narrows and pages a list of entries.
type Query struct {
	// Level keeps only the entries of this level. Empty keeps all.
	Level string
	// Search keeps only the entries that contain this text (case-insensitive) in
	// the message, environment, extra fields or stack. Empty keeps all.
	Search string
	// Page is the 1-based page number. Zero or less means the first page.
	Page int
	// PerPage is the page size. Zero or less means 50.
	PerPage int
}

// Result is one page of a [Select]ion.
type Result struct {
	// Entries are the entries of the page.
	Entries []Entry
	// Total is the number of entries that matched, over all pages.
	Total int
	// Page is the page number after clamping to the valid range.
	Page int
	// Pages is the number of pages, at least 1.
	Pages int
	// PerPage is the page size in use.
	PerPage int
	// Counts holds the number of entries per level before the level filter (the
	// text search still applies), plus the key "" for entries without a level.
	Counts map[string]int
}

// Select filters entries by level and text and returns one page of them. It
// keeps the order of entries.
func Select(entries []Entry, q Query) Result {
	per := q.PerPage
	if per <= 0 {
		per = 50
	}
	level := strings.ToLower(strings.TrimSpace(q.Level))
	search := strings.ToLower(strings.TrimSpace(q.Search))

	res := Result{PerPage: per, Counts: map[string]int{}}
	var matched []Entry
	for _, e := range entries {
		if search != "" && !entryContains(e, search) {
			continue
		}
		res.Counts[e.Level]++
		if level != "" && e.Level != level {
			continue
		}
		matched = append(matched, e)
	}
	res.Total = len(matched)
	res.Pages = max(1, (res.Total+per-1)/per)
	res.Page = min(max(q.Page, 1), res.Pages)
	start := (res.Page - 1) * per
	res.Entries = matched[start:min(start+per, len(matched))]

	return res
}

func entryContains(e Entry, lower string) bool {
	for _, s := range []string{e.Message, e.Env, e.Extra, e.Stack, e.InFile} {
		if strings.Contains(strings.ToLower(s), lower) {
			return true
		}
	}

	return false
}
