package geocoder

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// flexFloat decodes a JSON number or a numeric string. Anything else is NaN-free zero with ok false.
type flexFloat struct {
	value float64
	ok    bool
}

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	text := strings.Trim(string(data), `"`)
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return nil
	}
	f.value, f.ok = v, true

	return nil
}

// flexString decodes a JSON string or number as text.
type flexString string

func (s *flexString) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	if data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return nil
		}
		*s = flexString(strings.TrimSpace(text))

		return nil
	}
	if data[0] == '-' || (data[0] >= '0' && data[0] <= '9') {
		*s = flexString(string(data))
	}

	return nil
}

func (s flexString) String() string { return string(s) }

// coords builds validated coordinates, nil when a part is missing or invalid.
func coords(lat, lon flexFloat) *Coordinates {
	if !lat.ok || !lon.ok {
		return nil
	}
	c, err := NewCoordinates(lat.value, lon.value)
	if err != nil {
		return nil
	}

	return &c
}

func clean(s string) string { return strings.TrimSpace(s) }

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}

	return ""
}
