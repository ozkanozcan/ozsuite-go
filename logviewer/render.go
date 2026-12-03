package logviewer

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
)

//go:embed page.html
var pageSource string

var pageTemplate = template.Must(template.New("page").Parse(pageSource))

// Page is everything the HTML page needs. Build it, then call [RenderPage].
// The page has no external assets (no CDN, no script), so it works offline
// and under a strict Content-Security-Policy.
type Page struct {
	// Title is the page title. Empty means "Log viewer".
	Title string
	// BasePath is the URL path the viewer is served at, such as "/log-viewer".
	// Links and forms are built from it.
	BasePath string
	// Files are all log files, as returned by [Viewer.Files].
	Files []File
	// Current is the file being shown, if any.
	Current *File
	// Result is the page of entries of the current file.
	Result Result
	// Query is the filter that produced Result.
	Query Query
	// Plain reports a file with no recognizable entries.
	Plain bool
	// TooLarge reports that the current file is over the size limit and was not read.
	TooLarge bool
	// MaxFileSize is the size limit shown in the too-large notice.
	MaxFileSize int64
	// Notice is a message to show on top (for example "File cleaned.").
	Notice string
	// Error is an error message to show on top.
	Error string
	// Hint is a note shown when there are no files, such as how to enable the daily channel.
	Hint string
	// CSRFToken is put in the hidden "_token" field of the action forms. Leave
	// it empty when the application does not need one.
	CSRFToken string
	// AllowDownload, AllowClean and AllowDelete show the matching buttons.
	AllowDownload, AllowClean, AllowDelete bool
}

type navFolder struct {
	Name  string
	Files []navFile
}

type navFile struct {
	Name, URL, Size string
	Active          bool
}

type levelChip struct {
	Label, URL string
	Count      int
	Active     bool
	Class      string
}

type pageView struct {
	Page
	Title     string
	Nav       []navFolder
	Chips     []levelChip
	CurrentSz string
	Download  string
	Prev      string
	Next      string
	Levels    []string
	Total     int
	From, To  int
	ActionURL string
}

// RenderPage writes the HTML page of the viewer: the file list on the side and,
// for the current file, its entries with level badges, search, level filter,
// stack traces and pagination, plus the download, clean and delete buttons
// the page allows. Everything is HTML-escaped.
func RenderPage(w io.Writer, p Page) error {
	base := strings.TrimRight(p.BasePath, "/")
	v := pageView{Page: p, Title: p.Title, Levels: Levels(), ActionURL: base}
	if v.Title == "" {
		v.Title = "Log viewer"
	}
	cur := ""
	if p.Current != nil {
		cur = p.Current.Path
		v.CurrentSz = humanSize(p.Current.Size)
		v.Download = base + "/download?" + url.Values{"file": {cur}}.Encode()
	}

	v.Nav = navigation(p.Files, base, cur)
	if p.Current != nil && !p.TooLarge {
		link := func(level string, page int) string {
			return pageLink(base, cur, level, p.Query.Search, page)
		}
		v.Total = p.Result.Total
		if p.Result.Total > 0 {
			v.From = (p.Result.Page-1)*p.Result.PerPage + 1
			v.To = v.From + len(p.Result.Entries) - 1
		}
		if p.Result.Page > 1 {
			v.Prev = link(p.Query.Level, p.Result.Page-1)
		}
		if p.Result.Page < p.Result.Pages {
			v.Next = link(p.Query.Level, p.Result.Page+1)
		}
		all := 0
		for _, n := range p.Result.Counts {
			all += n
		}
		v.Chips = append(v.Chips, levelChip{Label: "all", URL: link("", 1), Count: all, Active: p.Query.Level == "", Class: "all"})
		for _, l := range Levels() {
			if n := p.Result.Counts[l]; n > 0 {
				v.Chips = append(v.Chips, levelChip{Label: l, URL: link(l, 1), Count: n, Active: p.Query.Level == l, Class: LevelClass(l)})
			}
		}
	}

	return pageTemplate.Execute(w, v)
}

func navigation(files []File, base, current string) []navFolder {
	var out []navFolder
	index := map[string]int{}
	for _, f := range files {
		i, ok := index[f.Folder]
		if !ok {
			name := f.Folder
			if name == "" {
				name = "."
			}
			out = append(out, navFolder{Name: name})
			i = len(out) - 1
			index[f.Folder] = i
		}
		out[i].Files = append(out[i].Files, navFile{
			Name:   f.Name,
			URL:    base + "?" + url.Values{"file": {f.Path}}.Encode(),
			Size:   humanSize(f.Size),
			Active: f.Path == current,
		})
	}

	return out
}

func pageLink(base, file, level, search string, page int) string {
	q := url.Values{"file": {file}}
	if level != "" {
		q.Set("level", level)
	}
	if search != "" {
		q.Set("q", search)
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}

	return base + "?" + q.Encode()
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
