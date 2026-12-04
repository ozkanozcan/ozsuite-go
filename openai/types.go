package openai

import "strings"

// Object is any JSON object returned by an endpoint without a dedicated type.
type Object = map[string]any

// Usage is token usage. Chat and completions use Prompt/Completion, Responses uses Input/Output.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens,omitempty"`
	CompletionTokens int `json:"completion_tokens,omitempty"`
	InputTokens      int `json:"input_tokens,omitempty"`
	OutputTokens     int `json:"output_tokens,omitempty"`
	TotalTokens      int `json:"total_tokens,omitempty"`
}

// ResponseObject is the answer of POST /responses.
type ResponseObject struct {
	ID        string   `json:"id"`
	Object    string   `json:"object"`
	CreatedAt float64  `json:"created_at"`
	Status    string   `json:"status"`
	Model     string   `json:"model"`
	Output    []Object `json:"output"`
	Usage     *Usage   `json:"usage,omitempty"`
	Error     Object   `json:"error,omitempty"`
}

// OutputText concatenates the text of every output_text part, like $response->outputText in PHP.
func (r ResponseObject) OutputText() string {
	var b strings.Builder
	for _, item := range r.Output {
		if item["type"] != "message" {
			continue
		}
		parts, _ := item["content"].([]any)
		for _, p := range parts {
			part, _ := p.(map[string]any)
			if part["type"] == "output_text" {
				if text, ok := part["text"].(string); ok {
					b.WriteString(text)
				}
			}
		}
	}

	return b.String()
}

// ResponseStreamEvent is one streamed event of the Responses API.
type ResponseStreamEvent struct {
	Type     string          `json:"type"`
	Delta    any             `json:"delta,omitempty"`
	Response *ResponseObject `json:"response,omitempty"`
}

// TextDelta returns the text of a response.output_text.delta event.
func (e ResponseStreamEvent) TextDelta() string {
	if e.Type != "response.output_text.delta" {
		return ""
	}
	s, _ := e.Delta.(string)

	return s
}

// ChatMessageOut is the assistant message of a choice.
type ChatMessageOut struct {
	Role      string   `json:"role"`
	Content   *string  `json:"content"`
	Refusal   *string  `json:"refusal,omitempty"`
	ToolCalls []Object `json:"tool_calls,omitempty"`
}

// ChatChoice is one choice of a ChatCompletion.
type ChatChoice struct {
	Index        int            `json:"index"`
	Message      ChatMessageOut `json:"message"`
	FinishReason string         `json:"finish_reason"`
}

// ChatCompletion is the answer of POST /chat/completions.
type ChatCompletion struct {
	ID      string       `json:"id"`
	Object  string       `json:"object"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Choices []ChatChoice `json:"choices"`
	Usage   *Usage       `json:"usage,omitempty"`
}

// Content returns the text of the first choice, or "".
func (c ChatCompletion) Content() string {
	if len(c.Choices) == 0 || c.Choices[0].Message.Content == nil {
		return ""
	}

	return *c.Choices[0].Message.Content
}

// ChunkChoice is one choice of a streamed chunk.
type ChunkChoice struct {
	Index        int            `json:"index"`
	Delta        ChatMessageOut `json:"delta"`
	FinishReason string         `json:"finish_reason"`
}

// ChatCompletionChunk is one streamed chunk of a chat completion.
type ChatCompletionChunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Model   string        `json:"model"`
	Choices []ChunkChoice `json:"choices"`
	Usage   *Usage        `json:"usage,omitempty"`
}

// DeltaContent returns the text delta of the first choice, or "".
func (c ChatCompletionChunk) DeltaContent() string {
	if len(c.Choices) == 0 || c.Choices[0].Delta.Content == nil {
		return ""
	}

	return *c.Choices[0].Delta.Content
}

// CompletionChoice is one choice of a legacy Completion.
type CompletionChoice struct {
	Text         string `json:"text"`
	Index        int    `json:"index"`
	FinishReason string `json:"finish_reason"`
}

// Completion is the answer of POST /completions.
type Completion struct {
	ID      string             `json:"id"`
	Model   string             `json:"model"`
	Choices []CompletionChoice `json:"choices"`
	Usage   *Usage             `json:"usage,omitempty"`
}

// Embedding is one embedding vector. The vector is empty when encoding_format is base64.
type Embedding struct {
	Index     int       `json:"index"`
	Embedding []float64 `json:"-"`
	Raw       any       `json:"embedding"`
}

// EmbeddingsResponse is the answer of POST /embeddings.
type EmbeddingsResponse struct {
	Model string      `json:"model"`
	Data  []Embedding `json:"data"`
	Usage *Usage      `json:"usage,omitempty"`
}

// Model is one model of GET /models.
type Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// Page is a list of objects with cursor pagination.
type Page[T any] struct {
	Data    []T    `json:"data"`
	HasMore bool   `json:"has_more"`
	FirstID string `json:"first_id"`
	LastID  string `json:"last_id"`
}

// Deleted is the answer of a delete call.
type Deleted struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Deleted bool   `json:"deleted"`
}

// FileObject is an uploaded file.
type FileObject struct {
	ID        string `json:"id"`
	Bytes     int64  `json:"bytes"`
	CreatedAt int64  `json:"created_at"`
	Filename  string `json:"filename"`
	Purpose   string `json:"purpose"`
	Status    string `json:"status,omitempty"`
}

// Image is one generated image.
type Image struct {
	URL           string `json:"url,omitempty"`
	B64JSON       string `json:"b64_json,omitempty"`
	RevisedPrompt string `json:"revised_prompt,omitempty"`
}

// ImagesResponse is the answer of the image endpoints.
type ImagesResponse struct {
	Created int64   `json:"created"`
	Data    []Image `json:"data"`
	Usage   Object  `json:"usage,omitempty"`
}

// Transcription is the answer of the transcription and translation endpoints (JSON formats).
type Transcription struct {
	Text string `json:"text"`
}

// ModerationResult is the verdict for one input.
type ModerationResult struct {
	Flagged        bool               `json:"flagged"`
	Categories     map[string]bool    `json:"categories"`
	CategoryScores map[string]float64 `json:"category_scores"`
}

// ModerationResponse is the answer of POST /moderations.
type ModerationResponse struct {
	ID      string             `json:"id"`
	Model   string             `json:"model"`
	Results []ModerationResult `json:"results"`
}

// ListParams are the cursor pagination parameters shared by the list endpoints.
type ListParams struct {
	Limit  int    `json:"limit,omitempty"`
	Order  string `json:"order,omitempty"`
	After  string `json:"after,omitempty"`
	Before string `json:"before,omitempty"`
}

// ChatMessage is a chat message for ChatRequest.
type ChatMessage struct {
	Role       string `json:"role"`
	Content    any    `json:"content"`
	ToolCallID string `json:"tool_call_id,omitempty"`
}

// System returns a system message.
func System(content string) ChatMessage { return ChatMessage{Role: "system", Content: content} }

// Developer returns a developer message.
func Developer(content string) ChatMessage { return ChatMessage{Role: "developer", Content: content} }

// User returns a user message.
func User(content string) ChatMessage { return ChatMessage{Role: "user", Content: content} }

// Assistant returns an assistant message.
func Assistant(content string) ChatMessage { return ChatMessage{Role: "assistant", Content: content} }

// ToolMessage returns a tool message answering a tool call.
func ToolMessage(toolCallID, content string) ChatMessage {
	return ChatMessage{Role: "tool", Content: content, ToolCallID: toolCallID}
}

// ChatRequest are the parameters of POST /chat/completions. Extra holds any
// other parameter, such as tools or response_format; it is merged into the body.
type ChatRequest struct {
	Model               string        `json:"model"`
	Messages            []ChatMessage `json:"messages"`
	Temperature         *float64      `json:"temperature,omitempty"`
	TopP                *float64      `json:"top_p,omitempty"`
	MaxCompletionTokens int           `json:"max_completion_tokens,omitempty"`
	N                   int           `json:"n,omitempty"`
	User                string        `json:"user,omitempty"`
	Extra               Object        `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r ChatRequest) MarshalJSON() ([]byte, error) {
	type plain ChatRequest

	return marshalWithExtra(plain(r), r.Extra)
}

// ResponseRequest are the parameters of POST /responses. Input is a string or a list of items.
type ResponseRequest struct {
	Model              string   `json:"model"`
	Input              any      `json:"input"`
	Instructions       string   `json:"instructions,omitempty"`
	PreviousResponseID string   `json:"previous_response_id,omitempty"`
	Temperature        *float64 `json:"temperature,omitempty"`
	MaxOutputTokens    int      `json:"max_output_tokens,omitempty"`
	Store              *bool    `json:"store,omitempty"`
	Extra              Object   `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r ResponseRequest) MarshalJSON() ([]byte, error) {
	type plain ResponseRequest

	return marshalWithExtra(plain(r), r.Extra)
}

// EmbeddingRequest are the parameters of POST /embeddings. Input is a string or a list of strings.
type EmbeddingRequest struct {
	Model      string `json:"model"`
	Input      any    `json:"input"`
	Dimensions int    `json:"dimensions,omitempty"`
	Extra      Object `json:"-"`
}

// MarshalJSON merges Extra into the body.
func (r EmbeddingRequest) MarshalJSON() ([]byte, error) {
	type plain EmbeddingRequest

	return marshalWithExtra(plain(r), r.Extra)
}
