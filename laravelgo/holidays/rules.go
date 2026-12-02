package holidays

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/holidays"
	"go.laravel.com/date"
	"go.laravel.com/validation"
)

// The rules below accept a time.Time, a date.Date or a string holding
// YYYY-MM-DD or an RFC 3339 timestamp; only the calendar day is checked. Like
// Laravel's own optional rules they accept an empty value: combine them with
// rule.Required when the field is mandatory. A value that is not a date fails
// with "The :attribute must be a valid date."

const (
	notADate        = "The :attribute must be a valid date."
	notABusinessDay = "The :attribute must be a business day."
	isAHoliday      = "The :attribute must not be a public holiday."
)

// BusinessDay validates that the field is a business day: not on the weekend
// and not a public or bank holiday. A half day is a business day. By default it
// checks the calendar the package was installed with, which needs the package
// to be installed (validation inside a request or a command); set Calendar to
// check against another calendar without the package.
type BusinessDay struct {
	// Calendar is the calendar to check. Nil means the installed package's
	// calendar.
	Calendar *core.Calendar
}

// Validate implements validation.Rule.
func (r BusinessDay) Validate(ctx context.Context, field validation.Field) error {
	return check(ctx, field, r.Calendar, notABusinessDay, func(cal *core.Calendar, day time.Time) (bool, error) {
		return cal.IsBusinessDay(day)
	})
}

// NotHoliday validates that the field is not a public or bank holiday. Unlike
// BusinessDay it accepts weekend days. By default it checks the calendar the
// package was installed with; set Calendar to check against another calendar.
type NotHoliday struct {
	// Calendar is the calendar to check. Nil means the installed package's
	// calendar.
	Calendar *core.Calendar
}

// Validate implements validation.Rule.
func (r NotHoliday) Validate(ctx context.Context, field validation.Field) error {
	return check(ctx, field, r.Calendar, isAHoliday, func(cal *core.Calendar, day time.Time) (bool, error) {
		holiday, err := cal.IsHoliday(day)
		return !holiday, err
	})
}

func check(
	ctx context.Context,
	field validation.Field,
	cal *core.Calendar,
	message string,
	pass func(*core.Calendar, time.Time) (bool, error),
) error {
	if field.Empty() {
		return nil
	}
	day, ok := dayOf(field)
	if !ok {
		return field.Fail(notADate)
	}
	if cal == nil {
		var err error
		if cal, err = installed(ctx); err != nil {
			return err
		}
	}
	ok, err := pass(cal, day)
	if err != nil {
		var yerr *core.YearOutOfRangeError
		if errors.As(err, &yerr) {
			return field.Fail(fmt.Sprintf("The :attribute must be a date from %d to %d.", yerr.Min, yerr.Max))
		}
		return err
	}
	if !ok {
		return field.Fail(message)
	}
	return nil
}

// installed returns the installed package's calendar, or an error (not a
// validation failure) when the application is missing.
func installed(ctx context.Context) (cal *core.Calendar, err error) {
	defer func() {
		if recover() != nil {
			cal, err = nil, errors.New("holidays: the validation rule needs the package installed in the application, or its Calendar field set")
		}
	}()
	return From(ctx), nil
}

func dayOf(field validation.Field) (time.Time, bool) {
	switch v := field.Value.(type) {
	case time.Time:
		return core.Day(v), !v.IsZero()
	case *time.Time:
		if v == nil {
			return time.Time{}, false
		}
		return core.Day(*v), !v.IsZero()
	case date.Date:
		return core.Date(v.Year, v.Month, v.Day), !v.IsZero()
	case *date.Date:
		if v == nil {
			return time.Time{}, false
		}
		return core.Date(v.Year, v.Month, v.Day), !v.IsZero()
	}
	return parseDay(field.String())
}

func parseDay(text string) (time.Time, bool) {
	text = strings.TrimSpace(text)
	if len(text) > 10 && (text[10] == 'T' || text[10] == ' ') {
		// A timestamp: the calendar day as written, whatever the offset.
		text = text[:10]
	}
	t, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, false
	}
	return core.Day(t), true
}
