// Package columnsortable adds column sorting to Laravel Go applications.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/columnsortable: it reads the settings from
// the environment, sorts model queries by the request's sort and direction
// ([Sorter]), and adds the sortablelink and sortableurl functions to every
// view. It is a community package, not an official Laravel package, and the
// counterpart of the PHP package kyslik/column-sortable.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{columnsortable.New()},
//
// Describe what a model lets requests sort by, once:
//
//	var userSorter = columnsortable.Sorter[User]{
//		Spec: columnsortable.NewSpec("users").
//			Sortable("id", "name", "email").
//			Relation(columnsortable.HasOne("detail", "user_details", "user_id", "id").Sortable("phone_number")),
//		Default: &columnsortable.DefaultSort{Column: "name"},
//	}
//
// and use it in a handler:
//
//	query, err := userSorter.Apply(r, model.Query[User]())
//	if err != nil {
//		return web.Fail(err) // user input: answer with a 400 if you prefer
//	}
//
// In a template:
//
//	<th>{{ sortablelink "name" }}</th>
//	<th>{{ sortablelink "name" "Username" (sortableQuery "filter" "active") (sortableAttrs "rel" "nofollow") }}</th>
package columnsortable

import (
	"context"
	"fmt"
	"html/template"
	"strings"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/columnsortable"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Spec says what a model lets requests sort by.
	Spec = core.Spec
	// Relation is a relation that ?sort=relation.column may sort by.
	Relation = core.Relation
	// Plan is what a request asks the query to do.
	Plan = core.Plan
	// Direction is asc or desc.
	Direction = core.Direction
	// DefaultSort is the default sort of a query.
	DefaultSort = core.DefaultSort
	// Input is the sort and direction of a request.
	Input = core.Input
	// Options are the settings of sorting and links.
	Options = core.Options
	// ColumnType is a column type of the columns option.
	ColumnType = core.ColumnType
	// RequestState is the path and query string links read.
	RequestState = core.RequestState
	// Link is a sortable header link.
	Link = core.Link
	// Query is an ordered list of query parameters.
	Query = core.Query
	// TitleFormat formats link titles.
	TitleFormat = core.TitleFormat
	// JoinType is left or inner.
	JoinType = core.JoinType
)

// Constants and constructors of the core module.
const (
	Asc       = core.Asc
	Desc      = core.Desc
	JoinLeft  = core.JoinLeft
	JoinInner = core.JoinInner
)

// Errors of the core module, for errors.Is. [Code] gives the PHP exception code.
var (
	ErrMalformedSort   = core.ErrMalformedSort
	ErrUnknownRelation = core.ErrUnknownRelation
	ErrNotJoinable     = core.ErrNotJoinable
	ErrInvalidOption   = core.ErrInvalidOption
)

// Constructors of the core module.
var (
	// NewSpec returns a spec for a table that allows nothing yet.
	NewSpec = core.NewSpec
	// HasOne declares a hasOne relation.
	HasOne = core.HasOne
	// BelongsTo declares a belongsTo relation.
	BelongsTo = core.BelongsTo
	// MorphOne declares a morphOne relation.
	MorphOne = core.MorphOne
	// Unsupported declares a relation that cannot be sorted by.
	Unsupported = core.Unsupported
	// NewLink returns a sortable link.
	NewLink = core.NewLink
	// ParseQuery parses a raw query string.
	ParseQuery = core.ParseQuery
	// NewRequestState returns the state of a path and raw query string.
	NewRequestState = core.NewRequestState
	// Code returns the PHP exception code of a sorting error.
	Code = core.Code
	// DefaultOptions returns the defaults of the PHP config file.
	DefaultOptions = core.DefaultOptions
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// AlphaRows and AlphaClass are the column names and icon class of the
	// alpha type (COLUMNSORTABLE_ALPHA_ROWS, COLUMNSORTABLE_ALPHA_CLASS).
	AlphaRows    []string
	AlphaClass   string
	AmountRows   []string
	AmountClass  string
	NumericRows  []string
	NumericClass string
	// ExtraColumns are more column types, after the three above (set in code).
	ExtraColumns []ColumnType
	// EnableIcons renders icons (COLUMNSORTABLE_ENABLE_ICONS).
	EnableIcons bool
	// DefaultIconSet is the icon class of a sorted column of no type.
	DefaultIconSet string
	// SortableIcon is the icon class of a column that is not sorted.
	SortableIcon string
	// ClickableIcon puts the icon inside the anchor.
	ClickableIcon bool
	// IconTextSeparator is the text between link and icon.
	IconTextSeparator string
	// AscSuffix and DescSuffix are appended to the icon class (-up and -down
	// for Font Awesome 5).
	AscSuffix, DescSuffix string
	// AnchorClass, ActiveAnchorClass and DirectionAnchorClassPrefix add classes.
	AnchorClass, ActiveAnchorClass, DirectionAnchorClassPrefix string
	// URIRelationColumnSeparator separates relation and column in sort=relation.column.
	URIRelationColumnSeparator string
	// FormattingFunction is ucfirst, lcfirst, ucwords, strtolower, strtoupper or none.
	FormattingFunction string
	// FormatCustomTitles formats custom titles too.
	FormatCustomTitles bool
	// InjectTitleAs adds the formatted title to the query under this key.
	InjectTitleAs string
	// AllowRequestModification makes a default sort visible to the links.
	AllowRequestModification bool
	// DefaultDirection is the direction of a default sort and of an invalid direction.
	DefaultDirection string
	// DefaultDirectionUnsorted is the first-click direction of a column.
	DefaultDirectionUnsorted string
	// DefaultFirstColumn uses the first sortable column as the default sort.
	DefaultFirstColumn bool
	// JoinType is left or inner.
	JoinType string
	// OverrideQueryString lets a link's own parameters win over the current query string.
	OverrideQueryString bool
}

// Options returns the settings as core options. The error wraps
// [ErrInvalidOption] for a bad formatting function, direction or join type.
func (c Config) Options() (Options, error) {
	format, err := core.ParseTitleFormat(c.FormattingFunction)
	if err != nil {
		return Options{}, err
	}
	join, err := core.ParseJoinType(c.JoinType)
	if err != nil {
		return Options{}, err
	}
	direction, err := parseDirection("COLUMNSORTABLE_DEFAULT_DIRECTION", c.DefaultDirection)
	if err != nil {
		return Options{}, err
	}
	unsorted, err := parseDirection("COLUMNSORTABLE_DEFAULT_DIRECTION_UNSORTED", c.DefaultDirectionUnsorted)
	if err != nil {
		return Options{}, err
	}

	columns := []ColumnType{
		{Name: "alpha", Rows: c.AlphaRows, Class: c.AlphaClass},
		{Name: "amount", Rows: c.AmountRows, Class: c.AmountClass},
		{Name: "numeric", Rows: c.NumericRows, Class: c.NumericClass},
	}

	return Options{
		Columns:                    append(columns, c.ExtraColumns...),
		EnableIcons:                c.EnableIcons,
		DefaultIconSet:             c.DefaultIconSet,
		SortableIcon:               c.SortableIcon,
		ClickableIcon:              c.ClickableIcon,
		IconTextSeparator:          c.IconTextSeparator,
		AscSuffix:                  c.AscSuffix,
		DescSuffix:                 c.DescSuffix,
		AnchorClass:                c.AnchorClass,
		ActiveAnchorClass:          c.ActiveAnchorClass,
		DirectionAnchorClassPrefix: c.DirectionAnchorClassPrefix,
		URIRelationColumnSeparator: c.URIRelationColumnSeparator,
		FormattingFunction:         format,
		FormatCustomTitles:         c.FormatCustomTitles,
		InjectTitleAs:              c.InjectTitleAs,
		AllowRequestModification:   c.AllowRequestModification,
		DefaultDirection:           direction,
		DefaultDirectionUnsorted:   unsorted,
		DefaultFirstColumn:         c.DefaultFirstColumn,
		JoinType:                   join,
		OverrideQueryString:        c.OverrideQueryString,
	}, nil
}

func parseDirection(name, value string) (Direction, error) {
	d, ok := core.ParseDirection(value)
	if !ok {
		return "", fmt.Errorf("%w: %s is %q, not asc or desc", ErrInvalidOption, name, value)
	}

	return d, nil
}

func configFromEnv(env *config.Env) Config {
	list := func(name string, fallback ...string) []string {
		if items := env.List(name); len(items) > 0 {
			return items
		}

		return fallback
	}

	return Config{
		AlphaRows:                  list("COLUMNSORTABLE_ALPHA_ROWS", "description", "email", "name", "slug"),
		AlphaClass:                 env.String("COLUMNSORTABLE_ALPHA_CLASS", "fa fa-sort-alpha"),
		AmountRows:                 list("COLUMNSORTABLE_AMOUNT_ROWS", "amount", "price"),
		AmountClass:                env.String("COLUMNSORTABLE_AMOUNT_CLASS", "fa fa-sort-amount"),
		NumericRows:                list("COLUMNSORTABLE_NUMERIC_ROWS", "created_at", "updated_at", "level", "id", "phone_number"),
		NumericClass:               env.String("COLUMNSORTABLE_NUMERIC_CLASS", "fa fa-sort-numeric"),
		EnableIcons:                env.Bool("COLUMNSORTABLE_ENABLE_ICONS", true),
		DefaultIconSet:             env.String("COLUMNSORTABLE_DEFAULT_ICON_SET", "fa fa-sort"),
		SortableIcon:               env.String("COLUMNSORTABLE_SORTABLE_ICON", "fa fa-sort"),
		ClickableIcon:              env.Bool("COLUMNSORTABLE_CLICKABLE_ICON", false),
		IconTextSeparator:          env.String("COLUMNSORTABLE_ICON_TEXT_SEPARATOR", " "),
		AscSuffix:                  env.String("COLUMNSORTABLE_ASC_SUFFIX", "-asc"),
		DescSuffix:                 env.String("COLUMNSORTABLE_DESC_SUFFIX", "-desc"),
		AnchorClass:                env.String("COLUMNSORTABLE_ANCHOR_CLASS", ""),
		ActiveAnchorClass:          env.String("COLUMNSORTABLE_ACTIVE_ANCHOR_CLASS", ""),
		DirectionAnchorClassPrefix: env.String("COLUMNSORTABLE_DIRECTION_ANCHOR_CLASS_PREFIX", ""),
		URIRelationColumnSeparator: env.String("COLUMNSORTABLE_URI_RELATION_COLUMN_SEPARATOR", "."),
		FormattingFunction:         env.String("COLUMNSORTABLE_FORMATTING_FUNCTION", "ucfirst"),
		FormatCustomTitles:         env.Bool("COLUMNSORTABLE_FORMAT_CUSTOM_TITLES", true),
		InjectTitleAs:              env.String("COLUMNSORTABLE_INJECT_TITLE_AS", ""),
		AllowRequestModification:   env.Bool("COLUMNSORTABLE_ALLOW_REQUEST_MODIFICATION", true),
		DefaultDirection:           env.String("COLUMNSORTABLE_DEFAULT_DIRECTION", "asc"),
		DefaultDirectionUnsorted:   env.String("COLUMNSORTABLE_DEFAULT_DIRECTION_UNSORTED", "asc"),
		DefaultFirstColumn:         env.Bool("COLUMNSORTABLE_DEFAULT_FIRST_COLUMN", false),
		JoinType:                   env.String("COLUMNSORTABLE_JOIN_TYPE", "left"),
		OverrideQueryString:        env.Bool("COLUMNSORTABLE_OVERRIDE_QUERY_STRING", false),
	}
}

// Package installs column sorting in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	manager   atomic.Pointer[Manager]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment.
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register reads the COLUMNSORTABLE_* settings, applies the configure functions
// and registers the package as a service, a web middleware that keeps the
// current request for the view functions, and the view functions sortablelink,
// sortableurl, sortableQuery and sortableAttrs. It returns an error, which
// stops the application from starting, when a setting is invalid. It is safe
// to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	opts, err := cfg.Options()
	if err != nil {
		return err
	}
	p.manager.Store(&Manager{cfg: cfg, opts: opts})

	app.Services(p)
	app.Middleware(func(m *laravel.Middleware) { m.Web.Append(web.MiddlewareFunc(p.exposeRequest)) })
	app.ViewFuncs(p.viewFuncs)

	return nil
}

// Manager returns the manager built by Register, or nil before that.
func (p *Package) Manager() *Manager { return p.manager.Load() }

// From returns the manager of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Manager {
	return laravel.ServicesOf[*Package](ctx).Manager()
}

// Manager holds the settings of an installed package.
type Manager struct {
	cfg  Config
	opts Options
}

// Config returns the settings in use.
func (m *Manager) Config() Config { return m.cfg }

// Options returns the core options built from the settings.
func (m *Manager) Options() Options { return m.opts }

// shared is what the middleware keeps for one request: the options and the
// state that default sorts and injected titles change.
type shared struct {
	opts  Options
	state *RequestState
}

type sharedKey struct{}

// StateOf returns the path and query string of r as links read them. Links are
// absolute with the application's URL, like urls.To.
func StateOf(r *web.Request) *RequestState {
	base := ""
	if url := urls.To(r, "/"); url != "" {
		base = strings.TrimRight(url, "/")
	}

	return core.NewRequestState(r.URL.Path, r.URL.RawQuery).WithBaseURL(base)
}

// QueryAppends returns the current query parameters without page, as a map for
// a paginator's query-string append (Laravel's withQueryString()).
func QueryAppends(r *web.Request) map[string]any {
	appends := map[string]any{}
	params := StateOf(r).Params().Except("page")
	for _, key := range params.Keys() {
		v, _ := params.Get(key)
		if v.IsString() {
			appends[key] = v.String()
		}
	}

	return appends
}

// exposeRequest is the web middleware that lets view functions, which receive
// only a context, find the request state they render for.
func (p *Package) exposeRequest(r *web.Request, next web.Next) *web.Response {
	opts := core.DefaultOptions()
	if m := p.Manager(); m != nil {
		opts = m.opts
	}
	s := &shared{opts: opts, state: StateOf(r)}

	return next(r.WithContext(context.WithValue(r.Context(), sharedKey{}, s)))
}

func sharedFrom(ctx context.Context) *shared {
	s, _ := ctx.Value(sharedKey{}).(*shared)

	return s
}

// viewFuncs returns the template functions. Laravel also calls it at startup
// with an empty context to learn the names, so the functions read their
// context only when a view calls them.
func (p *Package) viewFuncs(ctx context.Context) template.FuncMap {
	return template.FuncMap{
		// sortablelink column [title [query [attributes]]]
		"sortablelink": func(column string, args ...any) (template.HTML, error) {
			s := sharedFrom(ctx)
			if s == nil {
				return "", nil
			}
			link, err := buildLink(column, args)
			if err != nil {
				return "", err
			}
			html, err := link.Render(s.state, s.opts)
			if err != nil {
				return "", err
			}

			return template.HTML(html), nil //nolint:gosec // escaped by the core renderer
		},
		// sortableurl column [query [href]]
		"sortableurl": func(column string, args ...any) (string, error) {
			s := sharedFrom(ctx)
			if s == nil {
				return "", nil
			}
			link := core.NewLink(column)
			if len(args) > 0 {
				q, err := toQuery(args[0])
				if err != nil {
					return "", err
				}
				link = link.Query(q)
			}
			if len(args) > 1 && args[1] != nil {
				link = link.Href(fmt.Sprint(args[1]))
			}

			return link.URL(s.state, s.opts)
		},
		// sortableQuery "key" value ... builds the query parameters argument.
		"sortableQuery": func(pairs ...any) (Query, error) {
			if len(pairs)%2 != 0 {
				return Query{}, fmt.Errorf("sortableQuery needs key and value pairs, got %d arguments", len(pairs))
			}
			q := core.Query{}
			for i := 0; i < len(pairs); i += 2 {
				q = q.Set(fmt.Sprint(pairs[i]), pairs[i+1])
			}

			return q, nil
		},
		// sortableAttrs "name" "value" ... builds the attributes argument.
		"sortableAttrs": func(pairs ...string) (map[string]string, error) {
			if len(pairs)%2 != 0 {
				return nil, fmt.Errorf("sortableAttrs needs name and value pairs, got %d arguments", len(pairs))
			}
			attrs := make(map[string]string, len(pairs)/2)
			for i := 0; i < len(pairs); i += 2 {
				attrs[pairs[i]] = pairs[i+1]
			}

			return attrs, nil
		},
	}
}

func buildLink(column string, args []any) (*Link, error) {
	link := core.NewLink(column)

	if len(args) > 0 && args[0] != nil {
		switch title := args[0].(type) {
		case template.HTML:
			link = link.HTMLTitle(string(title))
		default:
			link = link.Title(fmt.Sprint(title))
		}
	}
	if len(args) > 1 && args[1] != nil {
		q, err := toQuery(args[1])
		if err != nil {
			return nil, err
		}
		link = link.Query(q)
	}
	if len(args) > 2 && args[2] != nil {
		switch attrs := args[2].(type) {
		case map[string]string:
			for _, k := range sortedKeys(attrs) {
				link = link.Attribute(k, attrs[k])
			}
		case map[string]any:
			keys := make([]string, 0, len(attrs))
			for k := range attrs {
				keys = append(keys, k)
			}
			sortStrings(keys)
			for _, k := range keys {
				if attrs[k] != nil {
					link = link.Attribute(k, fmt.Sprint(attrs[k]))
				}
			}
		default:
			return nil, fmt.Errorf("the attributes of a sortable link must be a map, not %T", args[2])
		}
	}

	return link, nil
}

func toQuery(v any) (Query, error) {
	switch q := v.(type) {
	case nil:
		return Query{}, nil
	case Query:
		return q, nil
	case map[string]any:
		value := core.ValueOf(q)
		arr, _ := value.Array()

		return arr, nil
	case map[string]string:
		out := Query{}
		for _, k := range sortedKeys(q) {
			out = out.Set(k, q[k])
		}

		return out, nil
	}

	return Query{}, fmt.Errorf("the query parameters of a sortable link must be a map, not %T", v)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)

	return keys
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
