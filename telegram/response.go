package telegram

import (
	"encoding/json"
	"errors"
	"time"
)

// ResponseParameters is the "parameters" object of a failed Bot API answer.
// A field is nil when Telegram did not send it. Other keys of the object are
// not modeled.
type ResponseParameters struct {
	// RetryAfter is the number of seconds Telegram asks to wait before the next
	// request. An explicit 0 is kept (non-nil).
	RetryAfter *float64 `json:"retry_after,omitempty"`
	// MigrateToChatID is the id of the supergroup a group chat became.
	MigrateToChatID *int64 `json:"migrate_to_chat_id,omitempty"`
}

// APIResponse is the whole Bot API answer envelope returned by
// Client.RequestRaw: ok, and result or description, error_code and parameters.
// Marshaled to JSON it gives the envelope Telegram sent (Status is not part of it).
type APIResponse struct {
	// OK is whether the call succeeded.
	OK bool
	// Result is the raw result of a successful call; its shape depends on the
	// method (true for setWebhook). Empty when the answer had none.
	Result json.RawMessage
	// Description is the human readable reason of a failure, with the bot token removed.
	Description string
	// ErrorCode is Telegram's error_code of a failure, 0 when it sent none.
	ErrorCode int
	// Parameters is Telegram's extra information of a failure, nil when absent.
	Parameters *ResponseParameters
	// Extra holds every other top-level field of the answer, as raw JSON.
	Extra map[string]json.RawMessage
	// Status is the HTTP status of the answer. It is not part of the envelope
	// and is not written to JSON.
	Status int

	method string
	body   json.RawMessage
}

// envelopeKeys are the top-level fields APIResponse models.
var envelopeKeys = map[string]struct{}{"ok": {}, "result": {}, "description": {}, "error_code": {}, "parameters": {}}

// UnmarshalJSON reads an envelope. It fails when the data is not a JSON object
// or has no boolean "ok".
func (r *APIResponse) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	var ok bool
	if raw, has := fields["ok"]; !has || json.Unmarshal(raw, &ok) != nil {
		return errors.New("telegram: the answer has no boolean ok field")
	}

	out := APIResponse{OK: ok, Status: r.Status, method: r.method}
	if raw, has := fields["result"]; has {
		out.Result = raw
	}
	if raw, has := fields["description"]; has {
		if err := json.Unmarshal(raw, &out.Description); err != nil {
			return err
		}
	}
	if raw, has := fields["error_code"]; has {
		if err := json.Unmarshal(raw, &out.ErrorCode); err != nil {
			return err
		}
	}
	if raw, has := fields["parameters"]; has && string(raw) != "null" {
		out.Parameters = new(ResponseParameters)
		if err := json.Unmarshal(raw, out.Parameters); err != nil {
			return err
		}
	}
	for key, raw := range fields {
		if _, known := envelopeKeys[key]; !known {
			if out.Extra == nil {
				out.Extra = map[string]json.RawMessage{}
			}
			out.Extra[key] = raw
		}
	}

	*r = out

	return nil
}

// MarshalJSON writes the envelope: ok, then result, description, error_code
// and parameters when set, and the Extra fields.
func (r APIResponse) MarshalJSON() ([]byte, error) {
	fields := map[string]any{"ok": r.OK}
	if len(r.Result) > 0 {
		fields["result"] = r.Result
	}
	if r.Description != "" {
		fields["description"] = r.Description
	}
	if r.ErrorCode != 0 {
		fields["error_code"] = r.ErrorCode
	}
	if r.Parameters != nil {
		fields["parameters"] = r.Parameters
	}
	for key, raw := range r.Extra {
		if _, known := envelopeKeys[key]; !known {
			fields[key] = raw
		}
	}

	return json.Marshal(fields)
}

// RetryAfter returns how long Telegram asked to wait (parameters.retry_after)
// and whether it said so at all. An explicit zero is (0, true).
func (r *APIResponse) RetryAfter() (time.Duration, bool) {
	if r == nil || r.Parameters == nil || r.Parameters.RetryAfter == nil {
		return 0, false
	}

	return time.Duration(*r.Parameters.RetryAfter * float64(time.Second)), true
}

// succeeded is true for ok:true with a 2xx HTTP status (or none recorded).
func (r *APIResponse) succeeded() bool {
	return r.OK && (r.Status == 0 || (r.Status >= 200 && r.Status < 300))
}

// Err returns nil for a successful answer, and otherwise the *APIError that
// Client.Request returns for it: Code is error_code, else the HTTP status. An
// ok:true answer with a non-2xx HTTP status counts as a failure too.
func (r *APIResponse) Err() error {
	if r == nil || r.succeeded() {
		return nil
	}

	return r.apiError()
}

func (r *APIResponse) apiError() *APIError {
	e := &APIError{Method: r.method, Code: r.ErrorCode, Description: r.Description, HTTPStatus: r.Status}
	if e.Code == 0 {
		e.Code = r.Status
	}
	if e.Description == "" {
		e.Description = unknownAPIError
	}
	if d, ok := r.RetryAfter(); ok {
		e.RetryAfter = d
	}
	if r.Parameters != nil && r.Parameters.MigrateToChatID != nil {
		e.MigrateToChatID = *r.Parameters.MigrateToChatID
	}

	return e
}

// resultOrBody is what Request returns for a successful answer: the result
// field, or the whole body when there is none.
func (r *APIResponse) resultOrBody() json.RawMessage {
	if len(r.Result) > 0 {
		return r.Result
	}

	return r.body
}
