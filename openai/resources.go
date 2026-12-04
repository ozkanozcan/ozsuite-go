package openai

import (
	"context"
	"net/http"
)

// Names of the resources, as recorded by the fake and used with AssertSent.
const (
	ResourceResponses              = "responses"
	ResourceChat                   = "chat"
	ResourceCompletions            = "completions"
	ResourceEmbeddings             = "embeddings"
	ResourceModels                 = "models"
	ResourceModerations            = "moderations"
	ResourceImages                 = "images"
	ResourceAudio                  = "audio"
	ResourceFiles                  = "files"
	ResourceFineTuning             = "fine_tuning"
	ResourceBatches                = "batches"
	ResourceAssistants             = "assistants"
	ResourceThreads                = "threads"
	ResourceMessages               = "messages"
	ResourceRuns                   = "runs"
	ResourceVectorStores           = "vector_stores"
	ResourceVectorStoreFiles       = "vector_store_files"
	ResourceVectorStoreFileBatches = "vector_store_file_batches"
	ResourceConversations          = "conversations"
)

const (
	get  = http.MethodGet
	post = http.MethodPost
	del  = http.MethodDelete
)

// Params are the parameters of a request: a map, a struct or anything that
// encodes to a JSON object.
type Params = any

func jsonReq(resource, method, verb, p string, params Params, beta bool) (*request, error) {
	r, err := newRequest(resource, method, verb, p).withJSON(params)
	if err != nil {
		return nil, err
	}
	r.beta = beta

	return r, nil
}

func listReq(resource, method, p string, params any, beta bool) (*request, error) {
	r, err := newRequest(resource, method, get, p).withQuery(params)
	if err != nil {
		return nil, err
	}
	r.beta = beta

	return r, nil
}

func plainReq(resource, method, verb, p string, beta bool) (*request, error) {
	r := newRequest(resource, method, verb, p)
	r.beta = beta

	return r, nil
}

// --- Responses ---

// ResponsesService is the Responses API. https://platform.openai.com/docs/api-reference/responses
type ResponsesService struct{ c *Client }

// Responses returns the Responses API: /responses.
func (c *Client) Responses() ResponsesService { return ResponsesService{c} }

// Create calls POST /responses.
func (s ResponsesService) Create(ctx context.Context, params Params) (ResponseObject, error) {
	r, err := jsonReq(ResourceResponses, "create", post, "/responses", params, false)

	return call[ResponseObject](ctx, s.c, r, err)
}

// CreateStream calls POST /responses with stream: true. Close the stream when done.
func (s ResponsesService) CreateStream(ctx context.Context, params Params) (*Stream[ResponseStreamEvent], error) {
	r, err := jsonReq(ResourceResponses, "create_stream", post, "/responses", params, false)
	if err == nil {
		r.streamed()
	}

	return callStream[ResponseStreamEvent](ctx, s.c, r, err)
}

// Retrieve calls GET /responses/{id}.
func (s ResponsesService) Retrieve(ctx context.Context, id string) (ResponseObject, error) {
	r, err := plainReq(ResourceResponses, "retrieve", get, "/responses/"+seg(id), false)

	return call[ResponseObject](ctx, s.c, r, err)
}

// Delete calls DELETE /responses/{id}.
func (s ResponsesService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceResponses, "delete", del, "/responses/"+seg(id), false)

	return call[Deleted](ctx, s.c, r, err)
}

// Cancel calls POST /responses/{id}/cancel, for background responses.
func (s ResponsesService) Cancel(ctx context.Context, id string) (ResponseObject, error) {
	r, err := plainReq(ResourceResponses, "cancel", post, "/responses/"+seg(id)+"/cancel", false)

	return call[ResponseObject](ctx, s.c, r, err)
}

// ListInputItems calls GET /responses/{id}/input_items.
func (s ResponsesService) ListInputItems(ctx context.Context, id string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceResponses, "list_input_items", "/responses/"+seg(id)+"/input_items", p, false)

	return call[Page[Object]](ctx, s.c, r, err)
}

// --- Chat ---

// ChatService is chat completions. https://platform.openai.com/docs/api-reference/chat
type ChatService struct{ c *Client }

// Chat returns chat completions: /chat/completions.
func (c *Client) Chat() ChatService { return ChatService{c} }

// Create calls POST /chat/completions.
func (s ChatService) Create(ctx context.Context, params Params) (ChatCompletion, error) {
	r, err := jsonReq(ResourceChat, "create", post, "/chat/completions", params, false)

	return call[ChatCompletion](ctx, s.c, r, err)
}

// CreateStream calls POST /chat/completions with stream: true. Close the stream when done.
func (s ChatService) CreateStream(ctx context.Context, params Params) (*Stream[ChatCompletionChunk], error) {
	r, err := jsonReq(ResourceChat, "create_stream", post, "/chat/completions", params, false)
	if err == nil {
		r.streamed()
	}

	return callStream[ChatCompletionChunk](ctx, s.c, r, err)
}

// Retrieve calls GET /chat/completions/{id}, for stored completions.
func (s ChatService) Retrieve(ctx context.Context, id string) (ChatCompletion, error) {
	r, err := plainReq(ResourceChat, "retrieve", get, "/chat/completions/"+seg(id), false)

	return call[ChatCompletion](ctx, s.c, r, err)
}

// List calls GET /chat/completions, for stored completions.
func (s ChatService) List(ctx context.Context, p ListParams) (Page[ChatCompletion], error) {
	r, err := listReq(ResourceChat, "list", "/chat/completions", p, false)

	return call[Page[ChatCompletion]](ctx, s.c, r, err)
}

// Update calls POST /chat/completions/{id}, to update the metadata of a stored completion.
func (s ChatService) Update(ctx context.Context, id string, params Params) (ChatCompletion, error) {
	r, err := jsonReq(ResourceChat, "update", post, "/chat/completions/"+seg(id), params, false)

	return call[ChatCompletion](ctx, s.c, r, err)
}

// Delete calls DELETE /chat/completions/{id}.
func (s ChatService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceChat, "delete", del, "/chat/completions/"+seg(id), false)

	return call[Deleted](ctx, s.c, r, err)
}

// ListMessages calls GET /chat/completions/{id}/messages.
func (s ChatService) ListMessages(ctx context.Context, id string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceChat, "list_messages", "/chat/completions/"+seg(id)+"/messages", p, false)

	return call[Page[Object]](ctx, s.c, r, err)
}

// --- Completions ---

// CompletionsService is legacy completions. https://platform.openai.com/docs/api-reference/completions
type CompletionsService struct{ c *Client }

// Completions returns legacy completions: /completions.
func (c *Client) Completions() CompletionsService { return CompletionsService{c} }

// Create calls POST /completions.
func (s CompletionsService) Create(ctx context.Context, params Params) (Completion, error) {
	r, err := jsonReq(ResourceCompletions, "create", post, "/completions", params, false)

	return call[Completion](ctx, s.c, r, err)
}

// CreateStream calls POST /completions with stream: true.
func (s CompletionsService) CreateStream(ctx context.Context, params Params) (*Stream[Completion], error) {
	r, err := jsonReq(ResourceCompletions, "create_stream", post, "/completions", params, false)
	if err == nil {
		r.streamed()
	}

	return callStream[Completion](ctx, s.c, r, err)
}

// --- Embeddings, models, moderations ---

// EmbeddingsService is embeddings. https://platform.openai.com/docs/api-reference/embeddings
type EmbeddingsService struct{ c *Client }

// Embeddings returns embeddings: /embeddings.
func (c *Client) Embeddings() EmbeddingsService { return EmbeddingsService{c} }

// Create calls POST /embeddings.
func (s EmbeddingsService) Create(ctx context.Context, params Params) (EmbeddingsResponse, error) {
	r, err := jsonReq(ResourceEmbeddings, "create", post, "/embeddings", params, false)

	return call[EmbeddingsResponse](ctx, s.c, r, err)
}

// ModelsService is models. https://platform.openai.com/docs/api-reference/models
type ModelsService struct{ c *Client }

// Models returns models: /models.
func (c *Client) Models() ModelsService { return ModelsService{c} }

// List calls GET /models.
func (s ModelsService) List(ctx context.Context) (Page[Model], error) {
	r, err := plainReq(ResourceModels, "list", get, "/models", false)

	return call[Page[Model]](ctx, s.c, r, err)
}

// Retrieve calls GET /models/{id}.
func (s ModelsService) Retrieve(ctx context.Context, id string) (Model, error) {
	r, err := plainReq(ResourceModels, "retrieve", get, "/models/"+seg(id), false)

	return call[Model](ctx, s.c, r, err)
}

// Delete calls DELETE /models/{id}, for fine-tuned models you own.
func (s ModelsService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceModels, "delete", del, "/models/"+seg(id), false)

	return call[Deleted](ctx, s.c, r, err)
}

// ModerationsService is moderations. https://platform.openai.com/docs/api-reference/moderations
type ModerationsService struct{ c *Client }

// Moderations returns moderations: /moderations.
func (c *Client) Moderations() ModerationsService { return ModerationsService{c} }

// Create calls POST /moderations.
func (s ModerationsService) Create(ctx context.Context, params Params) (ModerationResponse, error) {
	r, err := jsonReq(ResourceModerations, "create", post, "/moderations", params, false)

	return call[ModerationResponse](ctx, s.c, r, err)
}

// --- Images, audio, files ---

// ImagesService is images. https://platform.openai.com/docs/api-reference/images
type ImagesService struct{ c *Client }

// Images returns images: /images/generations, /images/edits, /images/variations.
func (c *Client) Images() ImagesService { return ImagesService{c} }

// Generate calls POST /images/generations.
func (s ImagesService) Generate(ctx context.Context, params Params) (ImagesResponse, error) {
	r, err := jsonReq(ResourceImages, "generate", post, "/images/generations", params, false)

	return call[ImagesResponse](ctx, s.c, r, err)
}

// Edit calls POST /images/edits with the image to edit and an optional mask (nil for none).
func (s ImagesService) Edit(ctx context.Context, image FileUpload, mask *FileUpload, params Params) (ImagesResponse, error) {
	files := []namedFile{{"image", image}}
	if mask != nil {
		files = append(files, namedFile{"mask", *mask})
	}
	r, err := newRequest(ResourceImages, "edit", post, "/images/edits").withForm(params, files...)

	return call[ImagesResponse](ctx, s.c, r, err)
}

// Variation calls POST /images/variations with the source image.
func (s ImagesService) Variation(ctx context.Context, image FileUpload, params Params) (ImagesResponse, error) {
	r, err := newRequest(ResourceImages, "variation", post, "/images/variations").withForm(params, namedFile{"image", image})

	return call[ImagesResponse](ctx, s.c, r, err)
}

// AudioService is audio. https://platform.openai.com/docs/api-reference/audio
type AudioService struct{ c *Client }

// Audio returns audio: speech, transcriptions, translations.
func (c *Client) Audio() AudioService { return AudioService{c} }

// Speech calls POST /audio/speech and returns the audio bytes.
func (s AudioService) Speech(ctx context.Context, params Params) ([]byte, error) {
	r, err := jsonReq(ResourceAudio, "speech", post, "/audio/speech", params, false)

	return callBytes(ctx, s.c, r, err)
}

// Transcribe calls POST /audio/transcriptions. For the text, srt and vtt
// formats use TranscribeText.
func (s AudioService) Transcribe(ctx context.Context, file FileUpload, params Params) (Transcription, error) {
	r, err := newRequest(ResourceAudio, "transcribe", post, "/audio/transcriptions").withForm(params, namedFile{"file", file})

	return call[Transcription](ctx, s.c, r, err)
}

// TranscribeText calls POST /audio/transcriptions for the plain text formats (text, srt, vtt).
func (s AudioService) TranscribeText(ctx context.Context, file FileUpload, params Params) (string, error) {
	r, err := newRequest(ResourceAudio, "transcribe", post, "/audio/transcriptions").withForm(params, namedFile{"file", file})
	b, err := callBytes(ctx, s.c, r, err)

	return string(b), err
}

// Translate calls POST /audio/translations.
func (s AudioService) Translate(ctx context.Context, file FileUpload, params Params) (Transcription, error) {
	r, err := newRequest(ResourceAudio, "translate", post, "/audio/translations").withForm(params, namedFile{"file", file})

	return call[Transcription](ctx, s.c, r, err)
}

// FilesService is files. https://platform.openai.com/docs/api-reference/files
type FilesService struct{ c *Client }

// Files returns files: /files.
func (c *Client) Files() FilesService { return FilesService{c} }

// List calls GET /files. params may set purpose, limit, order and after.
func (s FilesService) List(ctx context.Context, params Params) (Page[FileObject], error) {
	r, err := listReq(ResourceFiles, "list", "/files", params, false)

	return call[Page[FileObject]](ctx, s.c, r, err)
}

// Upload calls POST /files, uploading file for purpose (assistants, fine-tune, batch, ...).
func (s FilesService) Upload(ctx context.Context, file FileUpload, purpose string) (FileObject, error) {
	r, err := newRequest(ResourceFiles, "upload", post, "/files").withForm(Object{"purpose": purpose}, namedFile{"file", file})

	return call[FileObject](ctx, s.c, r, err)
}

// Retrieve calls GET /files/{id}.
func (s FilesService) Retrieve(ctx context.Context, id string) (FileObject, error) {
	r, err := plainReq(ResourceFiles, "retrieve", get, "/files/"+seg(id), false)

	return call[FileObject](ctx, s.c, r, err)
}

// Download calls GET /files/{id}/content and returns the file bytes.
func (s FilesService) Download(ctx context.Context, id string) ([]byte, error) {
	r, err := plainReq(ResourceFiles, "download", get, "/files/"+seg(id)+"/content", false)

	return callBytes(ctx, s.c, r, err)
}

// Delete calls DELETE /files/{id}.
func (s FilesService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceFiles, "delete", del, "/files/"+seg(id), false)

	return call[Deleted](ctx, s.c, r, err)
}

// --- Fine-tuning, batches ---

// FineTuningService is fine-tuning jobs. https://platform.openai.com/docs/api-reference/fine-tuning
type FineTuningService struct{ c *Client }

// FineTuning returns fine-tuning jobs: /fine_tuning/jobs.
func (c *Client) FineTuning() FineTuningService { return FineTuningService{c} }

// CreateJob calls POST /fine_tuning/jobs.
func (s FineTuningService) CreateJob(ctx context.Context, params Params) (Object, error) {
	r, err := jsonReq(ResourceFineTuning, "create_job", post, "/fine_tuning/jobs", params, false)

	return call[Object](ctx, s.c, r, err)
}

// ListJobs calls GET /fine_tuning/jobs.
func (s FineTuningService) ListJobs(ctx context.Context, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceFineTuning, "list_jobs", "/fine_tuning/jobs", p, false)

	return call[Page[Object]](ctx, s.c, r, err)
}

// RetrieveJob calls GET /fine_tuning/jobs/{id}.
func (s FineTuningService) RetrieveJob(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceFineTuning, "retrieve_job", get, "/fine_tuning/jobs/"+seg(id), false)

	return call[Object](ctx, s.c, r, err)
}

// CancelJob calls POST /fine_tuning/jobs/{id}/cancel.
func (s FineTuningService) CancelJob(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceFineTuning, "cancel_job", post, "/fine_tuning/jobs/"+seg(id)+"/cancel", false)

	return call[Object](ctx, s.c, r, err)
}

// ListJobEvents calls GET /fine_tuning/jobs/{id}/events.
func (s FineTuningService) ListJobEvents(ctx context.Context, id string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceFineTuning, "list_job_events", "/fine_tuning/jobs/"+seg(id)+"/events", p, false)

	return call[Page[Object]](ctx, s.c, r, err)
}

// ListJobCheckpoints calls GET /fine_tuning/jobs/{id}/checkpoints.
func (s FineTuningService) ListJobCheckpoints(ctx context.Context, id string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceFineTuning, "list_job_checkpoints", "/fine_tuning/jobs/"+seg(id)+"/checkpoints", p, false)

	return call[Page[Object]](ctx, s.c, r, err)
}

// BatchesService is batches. https://platform.openai.com/docs/api-reference/batch
type BatchesService struct{ c *Client }

// Batches returns batches: /batches.
func (c *Client) Batches() BatchesService { return BatchesService{c} }

// Create calls POST /batches.
func (s BatchesService) Create(ctx context.Context, params Params) (Object, error) {
	r, err := jsonReq(ResourceBatches, "create", post, "/batches", params, false)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /batches/{id}.
func (s BatchesService) Retrieve(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceBatches, "retrieve", get, "/batches/"+seg(id), false)

	return call[Object](ctx, s.c, r, err)
}

// Cancel calls POST /batches/{id}/cancel.
func (s BatchesService) Cancel(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceBatches, "cancel", post, "/batches/"+seg(id)+"/cancel", false)

	return call[Object](ctx, s.c, r, err)
}

// List calls GET /batches.
func (s BatchesService) List(ctx context.Context, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceBatches, "list", "/batches", p, false)

	return call[Page[Object]](ctx, s.c, r, err)
}
