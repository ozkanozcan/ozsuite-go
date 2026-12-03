package trend

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"
)

// Value is one period of a trend: its label and the aggregate computed over
// it.
type Value struct {
	// Date is the period label, formatted by Interval.Format, such as
	// "2024-03" for a month.
	Date string `json:"date"`
	// Aggregate is the aggregate. Periods without rows are 0.
	Aggregate float64 `json:"aggregate"`
}

// Fill merges grouped database rows with a zero for every period between
// start and end, as the PHP package's mapValuesToDates does: a row wins over
// the placeholder of its period, only the first row of a label is kept, and
// the result is sorted by label. Rows outside the range are kept.
func Fill(rows []Value, interval Interval, start, end time.Time) ([]Value, error) {
	return FillMax(rows, interval, start, end, DefaultMaxPeriods)
}

// FillMax is Fill with a limit on the number of periods, see
// Interval.PeriodsMax.
func FillMax(rows []Value, interval Interval, start, end time.Time, limit int) ([]Value, error) {
	periods, err := interval.PeriodsMax(start, end, limit)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(rows)+len(periods))
	values := make([]Value, 0, len(rows)+len(periods))
	for _, row := range rows {
		if _, dup := seen[row.Date]; dup {
			continue
		}
		seen[row.Date] = struct{}{}
		values = append(values, row)
	}
	for _, p := range periods {
		label := interval.Format(p)
		if _, dup := seen[label]; dup {
			continue
		}
		seen[label] = struct{}{}
		values = append(values, Value{Date: label})
	}

	sort.SliceStable(values, func(a, b int) bool { return values[a].Date < values[b].Date })
	return values, nil
}

// Series splits values into the labels and the numbers a chart takes.
func Series(values []Value) (labels []string, data []float64) {
	labels = make([]string, len(values))
	data = make([]float64, len(values))
	for i, v := range values {
		labels[i], data[i] = v.Date, v.Aggregate
	}
	return labels, data
}

// ToFloat converts a database value to a float64: integers, floats, decimals
// that arrive as text or bytes, and booleans. NULL (nil) is 0, like a period
// without rows. Anything else is an error.
func ToFloat(v any) (float64, error) {
	switch x := v.(type) {
	case nil:
		return 0, nil
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case int:
		return float64(x), nil
	case int32:
		return float64(x), nil
	case uint64:
		return float64(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case []byte:
		return parseFloat(string(x))
	case string:
		return parseFloat(x)
	}
	return 0, fmt.Errorf("trend: cannot read a %T as a number", v)
}

func parseFloat(s string) (float64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) {
		return 0, fmt.Errorf("trend: cannot read %q as a number", s)
	}
	return f, nil
}
