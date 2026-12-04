package geocoder

import (
	"context"
	"flag"
	"fmt"
	"strconv"

	core "github.com/ozkanozcan/ozsuite-go/geocoder"
	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// options are the flags both commands share.
type options struct {
	provider string
	limit    int
	locale   string
	format   string
}

func (o *options) flags(flags *flag.FlagSet) {
	flags.StringVar(&o.provider, "provider", "", "Ask this provider only, such as google_maps (see GEOCODER_PROVIDERS)")
	flags.IntVar(&o.limit, "limit", 0, "Maximum number of results")
	flags.StringVar(&o.locale, "locale", "", "Result language, such as en or tr")
	flags.StringVar(&o.format, "format", "", "Print each result as geojson, gpx, kml, wkb or wkt instead of a summary")
}

// geocoder applies the --provider and --limit flags.
func (o *options) geocoder(pkg *Package) (*core.Geocoder, error) {
	g := pkg.Geocoder()
	if g == nil {
		return nil, ErrNotRegistered
	}
	if o.format != "" {
		if _, err := core.NewDumper(o.format); err != nil {
			return nil, console.Usagef("%v", err)
		}
	}
	if o.provider != "" {
		var err error
		if g, err = g.Using(o.provider); err != nil {
			return nil, err
		}
	}
	if o.limit > 0 {
		g = g.WithLimit(o.limit)
	}

	return g, nil
}

func (o *options) print(out *console.Console, results core.Results) error {
	if len(results) == 0 {
		out.Warn("No results.")

		return nil
	}
	if o.format != "" {
		dumps, err := results.Dump(o.format)
		if err != nil {
			return err
		}
		for _, d := range dumps {
			out.Line(d)
		}

		return nil
	}
	for i, a := range results {
		label := a.FormattedAddress
		if label == "" {
			label = fmt.Sprintf("%s, %s, %s", a.StreetName, a.Locality, a.Country)
		}
		position := "no coordinates"
		if a.Coordinates != nil {
			position = fmt.Sprintf("%v, %v", a.Coordinates.Latitude, a.Coordinates.Longitude)
		}
		out.Linef("%d. %s (%s) via %s", i+1, label, position, a.ProvidedBy)
	}

	return nil
}

// geocodeCommand is geocoder:geocode.
type geocodeCommand struct {
	pkg *Package
	options
}

// Name implements laravel.Command.
func (*geocodeCommand) Name() string { return "geocoder:geocode" }

// Description implements laravel.Command.
func (*geocodeCommand) Description() string {
	return "Geocode an address or IP address with the configured providers"
}

// Flags declares --provider, --limit, --locale and --format.
func (c *geocodeCommand) Flags(flags *flag.FlagSet) { c.options.flags(flags) }

// Arguments declares the text to geocode.
func (*geocodeCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ADDRESS", Description: "The address, place name or IP address", Required: true}}
}

// Run implements laravel.Command.
func (c *geocodeCommand) Run(ctx context.Context, out *console.Console) error {
	g, err := c.geocoder(c.pkg)
	if err != nil {
		return err
	}
	if len(out.Args) == 0 {
		return console.Usagef("give the address to geocode")
	}
	query := core.NewGeocodeQuery(out.Args[0]).WithLocale(c.locale)

	results, err := g.GeocodeQuery(ctx, query)
	if err != nil {
		return fmt.Errorf("geocoding failed: %w", err)
	}

	return c.print(out, results)
}

// reverseCommand is geocoder:reverse.
type reverseCommand struct {
	pkg *Package
	options
}

// Name implements laravel.Command.
func (*reverseCommand) Name() string { return "geocoder:reverse" }

// Description implements laravel.Command.
func (*reverseCommand) Description() string {
	return "Reverse geocode a latitude and longitude with the configured providers"
}

// Flags declares --provider, --limit, --locale and --format.
func (c *reverseCommand) Flags(flags *flag.FlagSet) { c.options.flags(flags) }

// Arguments declares the position. Put -- before negative numbers.
func (*reverseCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "LATITUDE", Description: "Latitude in degrees (put -- before negative numbers)", Required: true},
		{Name: "LONGITUDE", Description: "Longitude in degrees", Required: true},
	}
}

// Run implements laravel.Command.
func (c *reverseCommand) Run(ctx context.Context, out *console.Console) error {
	g, err := c.geocoder(c.pkg)
	if err != nil {
		return err
	}
	if len(out.Args) < 2 {
		return console.Usagef("give the latitude and the longitude")
	}
	lat, err1 := strconv.ParseFloat(out.Args[0], 64)
	lon, err2 := strconv.ParseFloat(out.Args[1], 64)
	if err1 != nil || err2 != nil {
		return console.Usagef("the latitude and longitude must be numbers, got %q and %q", out.Args[0], out.Args[1])
	}
	query, err := core.NewReverseQuery(lat, lon)
	if err != nil {
		return console.Usagef("%v", err)
	}

	results, err := g.ReverseQuery(ctx, query.WithLocale(c.locale))
	if err != nil {
		return fmt.Errorf("reverse geocoding failed: %w", err)
	}

	return c.print(out, results)
}
