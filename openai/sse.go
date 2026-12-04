package openai

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"strings"
)

// SSEEvent is one dispatched server-sent event.
type SSEEvent struct {
	// Event is the event name, when the server sent one.
	Event string
	// Data is the joined data lines.
	Data string
}

// SSEReader reads server-sent events from a stream.
type SSEReader struct {
	r *bufio.Reader
}

// NewSSEReader reads events from r.
func NewSSEReader(r io.Reader) *SSEReader {
	return &SSEReader{r: bufio.NewReader(r)}
}

// Next returns the next event, or io.EOF when the stream ends.
func (s *SSEReader) Next() (SSEEvent, error) {
	var (
		event string
		data  []string
	)
	for {
		line, err := s.r.ReadString('\n')
		if err != nil && line == "" {
			if errors.Is(err, io.EOF) && len(data) > 0 {
				return SSEEvent{Event: event, Data: strings.Join(data, "\n")}, nil
			}

			return SSEEvent{}, err
		}
		line = strings.TrimRight(line, "\r\n")

		switch {
		case line == "":
			if len(data) > 0 {
				return SSEEvent{Event: event, Data: strings.Join(data, "\n")}, nil
			}
			event = ""
		case strings.HasPrefix(line, ":"):
		default:
			field, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "event":
				event = value
			case "data":
				data = append(data, value)
			}
		}

		if err != nil { // a final line without a newline: dispatch what we have
			if len(data) > 0 {
				return SSEEvent{Event: event, Data: strings.Join(data, "\n")}, nil
			}

			return SSEEvent{}, err
		}
	}
}

// Stream yields the decoded events of a streamed response. Close it when done.
type Stream[T any] struct {
	next  func() (T, error)
	close func() error
}

// Recv returns the next item, or io.EOF at the end of the stream (after the
// [DONE] marker). An error object in the stream is returned as *APIError.
func (s *Stream[T]) Recv() (T, error) { return s.next() }

// Close releases the underlying connection. It is safe to call more than once.
func (s *Stream[T]) Close() error {
	if s.close == nil {
		return nil
	}

	return s.close()
}

// All iterates over the items, stopping at the first error, which is yielded
// last (io.EOF is not yielded). The stream is closed when the loop ends.
func (s *Stream[T]) All() iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		defer func() { _ = s.Close() }()
		for {
			item, err := s.Recv()
			if errors.Is(err, io.EOF) {
				return
			}
			if !yield(item, err) || err != nil {
				return
			}
		}
	}
}

func newSSEStream[T any](body io.ReadCloser) *Stream[T] {
	reader := NewSSEReader(body)

	return &Stream[T]{
		next: func() (T, error) {
			var zero T
			event, err := reader.Next()
			if err != nil {
				return zero, err
			}
			if strings.TrimSpace(event.Data) == "[DONE]" {
				return zero, io.EOF
			}

			return decodeEvent[T](event.Data)
		},
		close: body.Close,
	}
}

func newSliceStream[T any](events []json.RawMessage) *Stream[T] {
	i := 0

	return &Stream[T]{next: func() (T, error) {
		var zero T
		if i >= len(events) {
			return zero, io.EOF
		}
		i++

		return decodeEvent[T](string(events[i-1]))
	}}
}

func decodeEvent[T any](data string) (T, error) {
	var zero T
	var probe struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal([]byte(data), &probe) == nil && len(probe.Error) > 0 && probe.Error[0] == '{' {
		return zero, newAPIError(500, []byte(data))
	}
	var out T
	if err := json.Unmarshal([]byte(data), &out); err != nil {
		return zero, err
	}

	return out, nil
}
