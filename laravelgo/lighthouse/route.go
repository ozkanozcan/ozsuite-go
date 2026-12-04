package lighthouse

import (
	"bytes"
	"encoding/json"
	"net/http"

	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// mount registers the GET and POST route of the configured group. The web group keeps its session
// but drops the CSRF check for this route: GraphQL clients do not send form tokens.
func (p *Package) mount(app *laravel.Registrar, rt *runtime) {
	cfg := rt.cfg
	if !cfg.RouteEnabled {
		return
	}
	register := func(route *routing.Router, _ *config.Config) {
		if cfg.RouteGroup == GroupWeb {
			route = route.Without(middleware.ValidateCSRFToken{})
		}
		route.Get(cfg.RouteURI, p.handle)
		route.Post(cfg.RouteURI, p.handle)
	}
	switch cfg.RouteGroup {
	case GroupAPI:
		app.API(register)
	case GroupWeb:
		app.Web(register)
	default:
		app.Bare(register)
	}
}

// Handler is the route handler. Mount it yourself when LIGHTHOUSE_ROUTE_ENABLED is false.
func (p *Package) Handler() web.Handler { return p.handle }

func (p *Package) handle(r *web.Request) *web.Response {
	rt := p.rt.Load()
	if rt == nil {
		return web.Abortf(http.StatusInternalServerError, "lighthouse: the package is not registered")
	}
	server, err := p.build(rt)
	if err != nil {
		return web.Fail(err)
	}

	// The request is the context: the core finds the database and the user through it.
	ctx := core.WithDataSource(r, rt.sourceFor(db.From(r).Dialect()))
	rec := &recorder{header: http.Header{}, status: http.StatusOK}
	server.ServeHTTP(rec, r.Request.WithContext(ctx))

	var res *web.Response
	if rec.header.Get("Content-Type") == "application/json" && json.Valid(rec.body.Bytes()) {
		res = web.JSON(json.RawMessage(rec.body.Bytes()))
	} else {
		res = web.Text(rec.body.String())
	}
	for key, values := range rec.header {
		if len(values) > 0 {
			res.WithHeader(key, values[0])
		}
	}
	return res.WithStatus(rec.status)
}

// recorder collects what the core writes.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(status int)      { r.status = status }
func (r *recorder) Write(p []byte) (int, error) { return r.body.Write(p) }
