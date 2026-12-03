package trend

import (
	"reflect"
	"testing"
)

func TestEmptyResultsAreFilledWithZeros(t *testing.T) {
	got, err := Fill(nil, Month, at(2024, 1, 1, 0, 0, 0), at(2024, 3, 31, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	want := []Value{{"2024-01", 0}, {"2024-02", 0}, {"2024-03", 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestRowsWinOverPlaceholdersAndTheResultIsSorted(t *testing.T) {
	rows := []Value{{"2024-03", 5}, {"2024-01", 2}}
	got, _ := Fill(rows, Month, at(2024, 1, 1, 0, 0, 0), at(2024, 3, 31, 0, 0, 0))
	want := []Value{{"2024-01", 2}, {"2024-02", 0}, {"2024-03", 5}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestOnlyTheFirstRowOfALabelIsKept(t *testing.T) {
	rows := []Value{{"2024-02", 1}, {"2024-02", 9}}
	got, _ := Fill(rows, Month, at(2024, 2, 1, 0, 0, 0), at(2024, 2, 28, 0, 0, 0))
	if !reflect.DeepEqual(got, []Value{{"2024-02", 1}}) {
		t.Errorf("got %v", got)
	}
}

func TestRowsOutsideThePeriodsAreKept(t *testing.T) {
	rows := []Value{{"2023-12", 4}}
	got, _ := Fill(rows, Month, at(2024, 1, 1, 0, 0, 0), at(2024, 1, 31, 0, 0, 0))
	want := []Value{{"2023-12", 4}, {"2024-01", 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestAnInvertedRangeKeepsTheRowsAndAddsNothing(t *testing.T) {
	rows := []Value{{"2024-02", 4}}
	got, err := Fill(rows, Month, at(2024, 3, 1, 0, 0, 0), at(2024, 1, 1, 0, 0, 0))
	if err != nil || !reflect.DeepEqual(got, rows) {
		t.Errorf("got %v %v", got, err)
	}
}

func TestFillDoesNotChangeItsInput(t *testing.T) {
	rows := []Value{{"2024-03", 5}, {"2024-01", 2}}
	_, _ = Fill(rows, Month, at(2024, 1, 1, 0, 0, 0), at(2024, 3, 31, 0, 0, 0))
	if rows[0].Date != "2024-03" {
		t.Errorf("input reordered: %v", rows)
	}
}

func TestFillRefusesTooManyPeriods(t *testing.T) {
	if _, err := FillMax(nil, Minute, at(2020, 1, 1, 0, 0, 0), at(2024, 1, 1, 0, 0, 0), 100); err == nil {
		t.Error("expected an error")
	}
}

func TestSeries(t *testing.T) {
	l, d := Series([]Value{{"a", 1}, {"b", 2.5}})
	if !reflect.DeepEqual(l, []string{"a", "b"}) || !reflect.DeepEqual(d, []float64{1, 2.5}) {
		t.Errorf("%v %v", l, d)
	}
}

func TestToFloat(t *testing.T) {
	for _, c := range []struct {
		in   any
		want float64
	}{
		{nil, 0}, {int64(3), 3}, {2.5, 2.5}, {[]byte("12.50"), 12.5}, {"7", 7}, {true, 1}, {false, 0}, {int(4), 4},
	} {
		got, err := ToFloat(c.in)
		if err != nil || got != c.want {
			t.Errorf("%#v: %v %v", c.in, got, err)
		}
	}
	for _, bad := range []any{"abc", struct{}{}, []byte("NaN")} {
		if _, err := ToFloat(bad); err == nil {
			t.Errorf("%#v: expected an error", bad)
		}
	}
}
