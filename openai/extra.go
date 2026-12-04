package openai

import (
	"encoding/json"
)

// marshalWithExtra encodes v and adds the keys of extra that v does not set.
func marshalWithExtra(v any, extra Object) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil || len(extra) == 0 {
		return b, err
	}
	m := map[string]any{}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	for k, val := range extra {
		if _, set := m[k]; !set {
			m[k] = val
		}
	}

	return json.Marshal(m)
}

// UnmarshalJSON reads the vector of an embedding; base64 vectors stay in Raw.
func (e *Embedding) UnmarshalJSON(data []byte) error {
	var raw struct {
		Index     int `json:"index"`
		Embedding any `json:"embedding"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	e.Index, e.Raw, e.Embedding = raw.Index, raw.Embedding, nil
	if items, ok := raw.Embedding.([]any); ok {
		e.Embedding = make([]float64, 0, len(items))
		for _, item := range items {
			if f, ok := item.(float64); ok {
				e.Embedding = append(e.Embedding, f)
			}
		}
	}

	return nil
}
