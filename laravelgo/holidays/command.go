package holidays

import (
	"context"
	"flag"
	"fmt"
	"html/template"
	"strconv"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/holidays"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
)

// ListCommand is the holidays:list console command: it lists the holidays of a
// year for the configured calendar, or for another country and region.
//
//	go run . holidays:list 2026
//	go run . holidays:list 2026 --country=GB --region=SCT
type ListCommand struct {
	country string
	region  string
}

// Name implements laravel.Command.
func (*ListCommand) Name() string { return "holidays:list" }

// Description implements laravel.Command.
func (*ListCommand) Description() string {
	return "List the holidays of a year for the configured calendar"
}

// Flags declares --country and --region.
func (c *ListCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.country, "country", "", "ISO country code, overriding HOLIDAYS_COUNTRY")
	flags.StringVar(&c.region, "region", "", "Region code, overriding HOLIDAYS_REGION")
}

// Arguments declares the optional year.
func (*ListCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "YEAR", Description: "The year (defaults to the current year)"},
	}
}

// Run implements laravel.Command.
func (c *ListCommand) Run(ctx context.Context, out *console.Console) error {
	cal, err := c.calendar(From(ctx))
	if err != nil {
		return err
	}

	year := date.Now(ctx).Year()
	if len(out.Args) > 0 {
		if year, err = strconv.Atoi(out.Args[0]); err != nil {
			return console.Usagef("the year must be a number, got %q", out.Args[0])
		}
	}

	list, err := cal.Holidays(year)
	if err != nil {
		return err
	}

	title := cal.Country().Name()
	if region, ok := cal.Region(); ok {
		title += " (" + region.Name + ")"
	}
	out.Infof("Holidays in %s, %d:", title, year)

	for _, h := range list {
		names := h.Name
		if h.LocalName != h.Name {
			names += " / " + h.LocalName
		}
		detail := h.Kind.String()
		if h.IsObserved() {
			detail += ", observed for " + h.ObservedFrom.Format(time.DateOnly)
		}
		out.Linef("%s  %s  %s [%s]", h.Date.Format(time.DateOnly), h.Date.Format("Mon"), names, detail)
	}
	return nil
}

// calendar applies the --country and --region flags to the configured
// calendar. A country flag drops the configured region (it belongs to the
// configured country) and keeps the configured weekend and locale.
func (c *ListCommand) calendar(configured *core.Calendar) (*core.Calendar, error) {
	cal := configured
	if c.country != "" {
		next, err := core.ForCode(c.country,
			core.WithWeekend(configured.Weekend()), core.WithLocale(configured.Locale()))
		if err != nil {
			return nil, err
		}
		cal = next
	}
	if c.region != "" {
		next, err := cal.With(core.WithRegion(c.region))
		if err != nil {
			return nil, err
		}
		cal = next
	}
	return cal, nil
}

// viewFuncs returns the template functions of the configured calendar:
//
//	{{if isHoliday .ShipsOn}}Ships after {{holidayName .ShipsOn}}{{end}}
//	{{if not (isBusinessDay .Date)}}Closed{{end}}
//
// Each takes a time.Time, a date.Date or a YYYY-MM-DD string.
func viewFuncs(cal *core.Calendar) func(context.Context) template.FuncMap {
	return func(context.Context) template.FuncMap {
		return template.FuncMap{
			"isHoliday": func(v any) (bool, error) {
				day, err := viewDay(v)
				if err != nil {
					return false, err
				}
				return cal.IsHoliday(day)
			},
			"isBusinessDay": func(v any) (bool, error) {
				day, err := viewDay(v)
				if err != nil {
					return false, err
				}
				return cal.IsBusinessDay(day)
			},
			"holidayName": func(v any) (string, error) {
				day, err := viewDay(v)
				if err != nil {
					return "", err
				}
				name, _, err := cal.HolidayName(day)
				return name, err
			},
		}
	}
}

func viewDay(v any) (time.Time, error) {
	switch v := v.(type) {
	case time.Time:
		return core.Day(v), nil
	case *time.Time:
		if v != nil {
			return core.Day(*v), nil
		}
	case date.Date:
		return core.Date(v.Year, v.Month, v.Day), nil
	case string:
		if day, ok := parseDay(v); ok {
			return day, nil
		}
	}
	return time.Time{}, fmt.Errorf("holidays: %v is not a date", v)
}
