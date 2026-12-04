package lighthouse

import (
	"bytes"
	"encoding/json"
)

// omap is a JSON object that keeps its keys in insertion order, as GraphQL responses must.
type omap struct {
	keys   []string
	values map[string]any
}

func newOmap(size int) *omap {
	return &omap{keys: make([]string, 0, size), values: make(map[string]any, size)}
}

func (m *omap) set(key string, value any) {
	if _, exists := m.values[key]; !exists {
		m.keys = append(m.keys, key)
	}
	m.values[key] = value
}

// MarshalJSON writes the object with its keys in order.
func (m *omap) MarshalJSON() ([]byte, error) {
	if m == nil {
		return []byte("null"), nil
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, key := range m.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		buf.Write(k)
		buf.WriteByte(':')
		v, err := json.Marshal(m.values[key])
		if err != nil {
			return nil, err
		}
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}
