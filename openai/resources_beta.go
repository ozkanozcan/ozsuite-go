package openai

import "context"

// AssistantsService is assistants, an Assistants API v2 beta resource.
// https://platform.openai.com/docs/api-reference/assistants
type AssistantsService struct{ c *Client }

// Assistants returns assistants: /assistants.
func (c *Client) Assistants() AssistantsService { return AssistantsService{c} }

// Create calls POST /assistants.
func (s AssistantsService) Create(ctx context.Context, params Params) (Object, error) {
	r, err := jsonReq(ResourceAssistants, "create", post, "/assistants", params, true)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /assistants/{id}.
func (s AssistantsService) Retrieve(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceAssistants, "retrieve", get, "/assistants/"+seg(id), true)

	return call[Object](ctx, s.c, r, err)
}

// Modify calls POST /assistants/{id}.
func (s AssistantsService) Modify(ctx context.Context, id string, params Params) (Object, error) {
	r, err := jsonReq(ResourceAssistants, "modify", post, "/assistants/"+seg(id), params, true)

	return call[Object](ctx, s.c, r, err)
}

// Delete calls DELETE /assistants/{id}.
func (s AssistantsService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceAssistants, "delete", del, "/assistants/"+seg(id), true)

	return call[Deleted](ctx, s.c, r, err)
}

// List calls GET /assistants.
func (s AssistantsService) List(ctx context.Context, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceAssistants, "list", "/assistants", p, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// ThreadsService is threads, an Assistants API v2 beta resource. Reach messages
// and runs with Messages and Runs. https://platform.openai.com/docs/api-reference/threads
type ThreadsService struct{ c *Client }

// Threads returns threads, messages and runs: /threads.
func (c *Client) Threads() ThreadsService { return ThreadsService{c} }

// Messages returns the messages of a thread.
func (s ThreadsService) Messages() MessagesService { return MessagesService(s) }

// Runs returns the runs of a thread.
func (s ThreadsService) Runs() RunsService { return RunsService(s) }

// Create calls POST /threads.
func (s ThreadsService) Create(ctx context.Context, params Params) (Object, error) {
	r, err := jsonReq(ResourceThreads, "create", post, "/threads", params, true)

	return call[Object](ctx, s.c, r, err)
}

// CreateAndRun calls POST /threads/runs: create a thread and run it in one call.
func (s ThreadsService) CreateAndRun(ctx context.Context, params Params) (Object, error) {
	r, err := jsonReq(ResourceThreads, "create_and_run", post, "/threads/runs", params, true)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /threads/{id}.
func (s ThreadsService) Retrieve(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceThreads, "retrieve", get, "/threads/"+seg(id), true)

	return call[Object](ctx, s.c, r, err)
}

// Modify calls POST /threads/{id}.
func (s ThreadsService) Modify(ctx context.Context, id string, params Params) (Object, error) {
	r, err := jsonReq(ResourceThreads, "modify", post, "/threads/"+seg(id), params, true)

	return call[Object](ctx, s.c, r, err)
}

// Delete calls DELETE /threads/{id}.
func (s ThreadsService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceThreads, "delete", del, "/threads/"+seg(id), true)

	return call[Deleted](ctx, s.c, r, err)
}

// MessagesService is thread messages. https://platform.openai.com/docs/api-reference/messages
type MessagesService struct{ c *Client }

// Create calls POST /threads/{thread}/messages.
func (s MessagesService) Create(ctx context.Context, thread string, params Params) (Object, error) {
	r, err := jsonReq(ResourceMessages, "create", post, "/threads/"+seg(thread)+"/messages", params, true)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /threads/{thread}/messages/{id}.
func (s MessagesService) Retrieve(ctx context.Context, thread, id string) (Object, error) {
	r, err := plainReq(ResourceMessages, "retrieve", get, "/threads/"+seg(thread)+"/messages/"+seg(id), true)

	return call[Object](ctx, s.c, r, err)
}

// Modify calls POST /threads/{thread}/messages/{id}.
func (s MessagesService) Modify(ctx context.Context, thread, id string, params Params) (Object, error) {
	r, err := jsonReq(ResourceMessages, "modify", post, "/threads/"+seg(thread)+"/messages/"+seg(id), params, true)

	return call[Object](ctx, s.c, r, err)
}

// Delete calls DELETE /threads/{thread}/messages/{id}.
func (s MessagesService) Delete(ctx context.Context, thread, id string) (Deleted, error) {
	r, err := plainReq(ResourceMessages, "delete", del, "/threads/"+seg(thread)+"/messages/"+seg(id), true)

	return call[Deleted](ctx, s.c, r, err)
}

// List calls GET /threads/{thread}/messages.
func (s MessagesService) List(ctx context.Context, thread string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceMessages, "list", "/threads/"+seg(thread)+"/messages", p, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// RunsService is thread runs and run steps. https://platform.openai.com/docs/api-reference/runs
type RunsService struct{ c *Client }

// Create calls POST /threads/{thread}/runs.
func (s RunsService) Create(ctx context.Context, thread string, params Params) (Object, error) {
	r, err := jsonReq(ResourceRuns, "create", post, "/threads/"+seg(thread)+"/runs", params, true)

	return call[Object](ctx, s.c, r, err)
}

// CreateStream calls POST /threads/{thread}/runs with stream: true; the events are decoded as objects.
func (s RunsService) CreateStream(ctx context.Context, thread string, params Params) (*Stream[Object], error) {
	r, err := jsonReq(ResourceRuns, "create_stream", post, "/threads/"+seg(thread)+"/runs", params, true)
	if err == nil {
		r.streamed()
	}

	return callStream[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /threads/{thread}/runs/{id}.
func (s RunsService) Retrieve(ctx context.Context, thread, id string) (Object, error) {
	r, err := plainReq(ResourceRuns, "retrieve", get, "/threads/"+seg(thread)+"/runs/"+seg(id), true)

	return call[Object](ctx, s.c, r, err)
}

// Modify calls POST /threads/{thread}/runs/{id}.
func (s RunsService) Modify(ctx context.Context, thread, id string, params Params) (Object, error) {
	r, err := jsonReq(ResourceRuns, "modify", post, "/threads/"+seg(thread)+"/runs/"+seg(id), params, true)

	return call[Object](ctx, s.c, r, err)
}

// Cancel calls POST /threads/{thread}/runs/{id}/cancel.
func (s RunsService) Cancel(ctx context.Context, thread, id string) (Object, error) {
	r, err := plainReq(ResourceRuns, "cancel", post, "/threads/"+seg(thread)+"/runs/"+seg(id)+"/cancel", true)

	return call[Object](ctx, s.c, r, err)
}

// SubmitToolOutputs calls POST /threads/{thread}/runs/{id}/submit_tool_outputs.
func (s RunsService) SubmitToolOutputs(ctx context.Context, thread, id string, params Params) (Object, error) {
	r, err := jsonReq(ResourceRuns, "submit_tool_outputs", post, "/threads/"+seg(thread)+"/runs/"+seg(id)+"/submit_tool_outputs", params, true)

	return call[Object](ctx, s.c, r, err)
}

// List calls GET /threads/{thread}/runs.
func (s RunsService) List(ctx context.Context, thread string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceRuns, "list", "/threads/"+seg(thread)+"/runs", p, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// ListSteps calls GET /threads/{thread}/runs/{run}/steps.
func (s RunsService) ListSteps(ctx context.Context, thread, run string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceRuns, "list_steps", "/threads/"+seg(thread)+"/runs/"+seg(run)+"/steps", p, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// RetrieveStep calls GET /threads/{thread}/runs/{run}/steps/{step}.
func (s RunsService) RetrieveStep(ctx context.Context, thread, run, step string) (Object, error) {
	r, err := plainReq(ResourceRuns, "retrieve_step", get, "/threads/"+seg(thread)+"/runs/"+seg(run)+"/steps/"+seg(step), true)

	return call[Object](ctx, s.c, r, err)
}

// VectorStoresService is vector stores (Assistants API v2). Reach files and
// file batches with Files and FileBatches. https://platform.openai.com/docs/api-reference/vector-stores
type VectorStoresService struct{ c *Client }

// VectorStores returns vector stores: /vector_stores.
func (c *Client) VectorStores() VectorStoresService { return VectorStoresService{c} }

// Files returns the files of a vector store.
func (s VectorStoresService) Files() VectorStoreFilesService { return VectorStoreFilesService(s) }

// FileBatches returns the file batches of a vector store.
func (s VectorStoresService) FileBatches() VectorStoreFileBatchesService {
	return VectorStoreFileBatchesService(s)
}

// Create calls POST /vector_stores.
func (s VectorStoresService) Create(ctx context.Context, params Params) (Object, error) {
	r, err := jsonReq(ResourceVectorStores, "create", post, "/vector_stores", params, true)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /vector_stores/{id}.
func (s VectorStoresService) Retrieve(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceVectorStores, "retrieve", get, "/vector_stores/"+seg(id), true)

	return call[Object](ctx, s.c, r, err)
}

// Modify calls POST /vector_stores/{id}.
func (s VectorStoresService) Modify(ctx context.Context, id string, params Params) (Object, error) {
	r, err := jsonReq(ResourceVectorStores, "modify", post, "/vector_stores/"+seg(id), params, true)

	return call[Object](ctx, s.c, r, err)
}

// Delete calls DELETE /vector_stores/{id}.
func (s VectorStoresService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceVectorStores, "delete", del, "/vector_stores/"+seg(id), true)

	return call[Deleted](ctx, s.c, r, err)
}

// List calls GET /vector_stores.
func (s VectorStoresService) List(ctx context.Context, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceVectorStores, "list", "/vector_stores", p, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// Search calls POST /vector_stores/{id}/search.
func (s VectorStoresService) Search(ctx context.Context, id string, params Params) (Page[Object], error) {
	r, err := jsonReq(ResourceVectorStores, "search", post, "/vector_stores/"+seg(id)+"/search", params, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// VectorStoreFilesService is the files of a vector store.
// https://platform.openai.com/docs/api-reference/vector-stores-files
type VectorStoreFilesService struct{ c *Client }

// Create calls POST /vector_stores/{store}/files, attaching an uploaded file.
func (s VectorStoreFilesService) Create(ctx context.Context, store string, params Params) (Object, error) {
	r, err := jsonReq(ResourceVectorStoreFiles, "create", post, "/vector_stores/"+seg(store)+"/files", params, true)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /vector_stores/{store}/files/{id}.
func (s VectorStoreFilesService) Retrieve(ctx context.Context, store, id string) (Object, error) {
	r, err := plainReq(ResourceVectorStoreFiles, "retrieve", get, "/vector_stores/"+seg(store)+"/files/"+seg(id), true)

	return call[Object](ctx, s.c, r, err)
}

// Delete calls DELETE /vector_stores/{store}/files/{id}.
func (s VectorStoreFilesService) Delete(ctx context.Context, store, id string) (Deleted, error) {
	r, err := plainReq(ResourceVectorStoreFiles, "delete", del, "/vector_stores/"+seg(store)+"/files/"+seg(id), true)

	return call[Deleted](ctx, s.c, r, err)
}

// List calls GET /vector_stores/{store}/files.
func (s VectorStoreFilesService) List(ctx context.Context, store string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceVectorStoreFiles, "list", "/vector_stores/"+seg(store)+"/files", p, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// Content calls GET /vector_stores/{store}/files/{id}/content.
func (s VectorStoreFilesService) Content(ctx context.Context, store, id string) (Page[Object], error) {
	r, err := plainReq(ResourceVectorStoreFiles, "content", get, "/vector_stores/"+seg(store)+"/files/"+seg(id)+"/content", true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// VectorStoreFileBatchesService is the file batches of a vector store.
// https://platform.openai.com/docs/api-reference/vector-stores-file-batches
type VectorStoreFileBatchesService struct{ c *Client }

// Create calls POST /vector_stores/{store}/file_batches.
func (s VectorStoreFileBatchesService) Create(ctx context.Context, store string, params Params) (Object, error) {
	r, err := jsonReq(ResourceVectorStoreFileBatches, "create", post, "/vector_stores/"+seg(store)+"/file_batches", params, true)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /vector_stores/{store}/file_batches/{id}.
func (s VectorStoreFileBatchesService) Retrieve(ctx context.Context, store, id string) (Object, error) {
	r, err := plainReq(ResourceVectorStoreFileBatches, "retrieve", get, "/vector_stores/"+seg(store)+"/file_batches/"+seg(id), true)

	return call[Object](ctx, s.c, r, err)
}

// Cancel calls POST /vector_stores/{store}/file_batches/{id}/cancel.
func (s VectorStoreFileBatchesService) Cancel(ctx context.Context, store, id string) (Object, error) {
	r, err := plainReq(ResourceVectorStoreFileBatches, "cancel", post, "/vector_stores/"+seg(store)+"/file_batches/"+seg(id)+"/cancel", true)

	return call[Object](ctx, s.c, r, err)
}

// ListFiles calls GET /vector_stores/{store}/file_batches/{id}/files.
func (s VectorStoreFileBatchesService) ListFiles(ctx context.Context, store, id string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceVectorStoreFileBatches, "list_files", "/vector_stores/"+seg(store)+"/file_batches/"+seg(id)+"/files", p, true)

	return call[Page[Object]](ctx, s.c, r, err)
}

// ConversationsService is conversations. https://platform.openai.com/docs/api-reference/conversations
type ConversationsService struct{ c *Client }

// Conversations returns conversations: /conversations.
func (c *Client) Conversations() ConversationsService { return ConversationsService{c} }

// Create calls POST /conversations.
func (s ConversationsService) Create(ctx context.Context, params Params) (Object, error) {
	r, err := jsonReq(ResourceConversations, "create", post, "/conversations", params, false)

	return call[Object](ctx, s.c, r, err)
}

// Retrieve calls GET /conversations/{id}.
func (s ConversationsService) Retrieve(ctx context.Context, id string) (Object, error) {
	r, err := plainReq(ResourceConversations, "retrieve", get, "/conversations/"+seg(id), false)

	return call[Object](ctx, s.c, r, err)
}

// Update calls POST /conversations/{id}, to update the metadata.
func (s ConversationsService) Update(ctx context.Context, id string, params Params) (Object, error) {
	r, err := jsonReq(ResourceConversations, "update", post, "/conversations/"+seg(id), params, false)

	return call[Object](ctx, s.c, r, err)
}

// Delete calls DELETE /conversations/{id}.
func (s ConversationsService) Delete(ctx context.Context, id string) (Deleted, error) {
	r, err := plainReq(ResourceConversations, "delete", del, "/conversations/"+seg(id), false)

	return call[Deleted](ctx, s.c, r, err)
}

// CreateItems calls POST /conversations/{id}/items.
func (s ConversationsService) CreateItems(ctx context.Context, id string, params Params) (Page[Object], error) {
	r, err := jsonReq(ResourceConversations, "create_items", post, "/conversations/"+seg(id)+"/items", params, false)

	return call[Page[Object]](ctx, s.c, r, err)
}

// ListItems calls GET /conversations/{id}/items.
func (s ConversationsService) ListItems(ctx context.Context, id string, p ListParams) (Page[Object], error) {
	r, err := listReq(ResourceConversations, "list_items", "/conversations/"+seg(id)+"/items", p, false)

	return call[Page[Object]](ctx, s.c, r, err)
}

// RetrieveItem calls GET /conversations/{id}/items/{item}.
func (s ConversationsService) RetrieveItem(ctx context.Context, id, item string) (Object, error) {
	r, err := plainReq(ResourceConversations, "retrieve_item", get, "/conversations/"+seg(id)+"/items/"+seg(item), false)

	return call[Object](ctx, s.c, r, err)
}

// DeleteItem calls DELETE /conversations/{id}/items/{item}.
func (s ConversationsService) DeleteItem(ctx context.Context, id, item string) (Object, error) {
	r, err := plainReq(ResourceConversations, "delete_item", del, "/conversations/"+seg(id)+"/items/"+seg(item), false)

	return call[Object](ctx, s.c, r, err)
}
