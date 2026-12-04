package localization

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

type localesCommand struct{}

func (*localesCommand) Name() string        { return "localization:locales" }
func (*localesCommand) Description() string { return "List the supported locales and their URL codes" }

func (*localesCommand) Run(ctx context.Context, out *console.Console) error {
	loc := From(ctx)
	var rows [][]string
	for _, l := range loc.Ordered() {
		mark := ""
		if l.Code == loc.Default() {
			mark = "default"
			if loc.HideDefault() {
				mark += ", hidden"
			}
		}
		prefix := loc.Prefix(l.Code)
		if prefix == "" {
			prefix = "-"
		}
		rows = append(rows, []string{l.Code, prefix, l.Name, l.Native, l.Script, l.Direction(), l.Regional, mark})
	}
	out.Table([]string{"Locale", "URL", "Name", "Native", "Script", "Dir", "Regional", ""}, rows)
	return nil
}

type routesCommand struct{}

func (*routesCommand) Name() string { return "localization:routes" }
func (*routesCommand) Description() string {
	return "List the translated route segments for a locale (like route:trans:list)"
}
func (*routesCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "LOCALE", Description: "The locale to list routes for", Required: true}}
}

func (*routesCommand) Run(ctx context.Context, out *console.Console) error {
	loc := From(ctx)
	if len(out.Args) == 0 {
		return console.Usagef("give a locale")
	}
	locale := out.Args[0]
	if _, ok := loc.Locale(locale); !ok {
		return console.Usagef("Unsupported locale: %q (supported: %s)", locale, strings.Join(loc.Codes(), ", "))
	}
	var rows [][]string
	for _, key := range loc.TranslatedRoutes() {
		url, _ := loc.RouteURL(contextForCommand(), locale, key, nil, false)
		rows = append(rows, []string{key, loc.Trans(key, locale), url})
	}
	out.Table([]string{"Key", "Segment", "URL"}, rows)
	return nil
}
