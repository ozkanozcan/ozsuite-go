package fastexcel

import (
	"fmt"
	"iter"
	"reflect"
	"sort"
	"strings"
	"sync"
)

// Source yields the rows of one sheet. A non-nil error ends the iteration and
// fails the export. Sources are consumed once.
type Source = iter.Seq2[Row, error]

// RowConverter is implemented by values that know how to become a row, like
// Laravel's toArray. It is checked before the struct and map conversions.
type RowConverter interface {
	ExcelRow() Row
}

// Rows turns data into a [Source]. It accepts:
//
//   - a [Source], an iter.Seq[Row] or an iter.Seq[any],
//   - a slice or array of any element accepted by [ToRow],
//   - a single row-like value (it becomes one row).
//
// An unsupported value gives a source that fails with [ErrUnsupportedData].
// For other iterators use [FromSeq] and [FromSeq2], and for a per-item
// callback [MapSlice] and [MapSeq].
func Rows(data any) Source {
	switch d := data.(type) {
	case nil:
		return func(yield func(Row, error) bool) {}
	case Source:
		return d
	case iter.Seq[Row]:
		return FromSeq(d)
	case iter.Seq[any]:
		return FromSeq(d)
	case []Row:
		return FromSlice(d)
	case [][]any:
		return FromSlice(d)
	case []map[string]any:
		return FromSlice(d)
	case []any:
		return FromSlice(d)
	}

	v := reflect.ValueOf(data)
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		return func(yield func(Row, error) bool) {
			for i := range v.Len() {
				row, err := ToRow(v.Index(i).Interface())
				if !yield(row, err) || err != nil {
					return
				}
			}
		}
	}

	return func(yield func(Row, error) bool) {
		row, err := ToRow(data)
		yield(row, err)
	}
}

// FromSlice yields one row per item of the slice, converted with [ToRow].
func FromSlice[T any](items []T) Source {
	return func(yield func(Row, error) bool) {
		for _, item := range items {
			row, err := ToRow(item)
			if !yield(row, err) || err != nil {
				return
			}
		}
	}
}

// FromSeq yields one row per item of the iterator, converted with [ToRow].
func FromSeq[T any](seq iter.Seq[T]) Source {
	return func(yield func(Row, error) bool) {
		for item := range seq {
			row, err := ToRow(item)
			if !yield(row, err) || err != nil {
				return
			}
		}
	}
}

// FromSeq2 yields one row per item of an iterator that can fail, such as a
// database cursor (the Laravel Go model builder's Cursor and Lazy methods
// return iter.Seq2[T, error]). The first error ends the export.
func FromSeq2[T any](seq iter.Seq2[T, error]) Source {
	return func(yield func(Row, error) bool) {
		for item, err := range seq {
			if err != nil {
				yield(Row{}, err)

				return
			}
			row, err := ToRow(item)
			if !yield(row, err) || err != nil {
				return
			}
		}
	}
}

// MapSlice builds rows with a callback, like the callback of PHP's export().
// The callback returns false to skip an item.
func MapSlice[T any](items []T, fn func(T) (Row, bool)) Source {
	return func(yield func(Row, error) bool) {
		for _, item := range items {
			if row, ok := fn(item); ok && !yield(row, nil) {
				return
			}
		}
	}
}

// MapSeq is [MapSlice] for an iterator.
func MapSeq[T any](seq iter.Seq[T], fn func(T) (Row, bool)) Source {
	return func(yield func(Row, error) bool) {
		for item := range seq {
			if row, ok := fn(item); ok && !yield(row, nil) {
				return
			}
		}
	}
}

// MapSeq2 is [MapSlice] for an iterator that can fail, such as a database cursor.
func MapSeq2[T any](seq iter.Seq2[T, error], fn func(T) (Row, bool)) Source {
	return func(yield func(Row, error) bool) {
		for item, err := range seq {
			if err != nil {
				yield(Row{}, err)

				return
			}
			if row, ok := fn(item); ok && !yield(row, nil) {
				return
			}
		}
	}
}

// Collect reads a source to the end into a slice.
func Collect(src Source) ([]Row, error) {
	var out []Row
	for row, err := range src {
		if err != nil {
			return out, err
		}
		out = append(out, row)
	}

	return out, nil
}

// ToRow converts one item to a row:
//
//   - [Row]: as is; a [RowConverter]: its ExcelRow,
//   - map with string keys: keys sorted alphabetically,
//   - slice or array: a positional row,
//   - struct or pointer to struct: one column per exported field, named by the
//     `excel` tag, else the `json` tag, else the field name. `excel:"-"` skips a
//     field. Embedded structs are flattened. A nil pointer is an empty row.
func ToRow(item any) (Row, error) {
	switch t := item.(type) {
	case Row:
		return t, nil
	case RowConverter:
		return t.ExcelRow(), nil
	case map[string]any:
		return mapRow(t), nil
	case []any:
		return Row{Values: t}, nil
	}

	v := reflect.ValueOf(item)
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return Row{}, nil
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return Row{}, nil
	}

	switch v.Kind() {
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String {
			break
		}
		m := make(map[string]any, v.Len())
		for _, k := range v.MapKeys() {
			m[k.String()] = v.MapIndex(k).Interface()
		}

		return mapRow(m), nil
	case reflect.Slice, reflect.Array:
		vals := make([]any, v.Len())
		for i := range vals {
			vals[i] = v.Index(i).Interface()
		}

		return Row{Values: vals}, nil
	case reflect.Struct:
		var r Row
		appendStruct(&r, v)

		return r, nil
	}

	return Row{}, fmt.Errorf("%w: %T is not a row, map, slice or struct", ErrUnsupportedData, item)
}

func mapRow(m map[string]any) Row {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	r := Row{Keys: keys, Values: make([]any, len(keys))}
	for i, k := range keys {
		r.Values[i] = m[k]
	}

	return r
}

type fieldInfo struct {
	index int
	name  string
	embed bool
}

var fieldCache sync.Map // reflect.Type -> []fieldInfo

func structFields(t reflect.Type) []fieldInfo {
	if cached, ok := fieldCache.Load(t); ok {
		return cached.([]fieldInfo)
	}
	var out []fieldInfo
	for i := range t.NumField() {
		f := t.Field(i)
		tag, hasTag := f.Tag.Lookup("excel")
		if !hasTag {
			tag = f.Tag.Get("json")
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			continue
		}
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if f.Anonymous && ft.Kind() == reflect.Struct && name == "" && ft.PkgPath() != "time" {
			out = append(out, fieldInfo{index: i, embed: true})

			continue
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out = append(out, fieldInfo{index: i, name: name})
	}
	fieldCache.Store(t, out)

	return out
}

func appendStruct(r *Row, v reflect.Value) {
	for _, f := range structFields(v.Type()) {
		fv := v.Field(f.index)
		if f.embed {
			for fv.Kind() == reflect.Pointer && !fv.IsNil() {
				fv = fv.Elem()
			}
			if fv.Kind() == reflect.Struct {
				appendStruct(r, fv)
			}

			continue
		}
		if !fv.CanInterface() {
			continue
		}
		r.Keys = append(r.Keys, f.name)
		r.Values = append(r.Values, fv.Interface())
	}
}
