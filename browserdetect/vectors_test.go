package browserdetect_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/browserdetect"
)

type vector struct {
	UserAgent string         `json:"userAgent"`
	Expect    map[string]any `json:"expect"`
}

// TestVectors compares every key of every vector. The file is shared with the
// Rust crate laravel-browser-detect.
func TestVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}

	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}

	if len(vectors) < 30 {
		t.Fatalf("keep a broad set of vectors, have %d", len(vectors))
	}

	parser := newParser(t)

	for _, v := range vectors {
		encoded, err := json.Marshal(parser.Parse(v.UserAgent))
		if err != nil {
			t.Fatal(err)
		}

		var got map[string]any
		if err := json.Unmarshal(encoded, &got); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, v.Expect) {
			for key, want := range v.Expect {
				if !reflect.DeepEqual(got[key], want) {
					t.Errorf("User-Agent %q: %s = %v, want %v", v.UserAgent, key, got[key], want)
				}
			}
		}
	}
}

func newParser(t *testing.T, options ...browserdetect.Option) *browserdetect.Parser {
	t.Helper()

	parser, err := browserdetect.New(options...)
	if err != nil {
		t.Fatal(err)
	}

	return parser
}
