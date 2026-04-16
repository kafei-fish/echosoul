package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/api/dto"
	"github.com/LiXiaolong/echosoul/internal/api/handler"
	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/etl/transform"
	"github.com/LiXiaolong/echosoul/internal/usecase/ingest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ===================== stubs for IngestUseCase =====================

type stubLoader struct{}

func (stubLoader) Load(_ context.Context, content, title, source string) (*entity.Document, error) {
	return entity.NewDocument(title, content, source)
}

type stubBatchEmbedder struct{}

func (stubBatchEmbedder) EmbedBatch(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{0.1, 0.2}
	}
	return out, nil
}

type stubVectorStore struct{}

func (stubVectorStore) Upsert(_ context.Context, _ []*entity.Memory) error                      { return nil }
func (stubVectorStore) Search(_ context.Context, _ []float32, _ int) ([]*entity.Memory, error) { return nil, nil }

type stubWriter struct{}

func (stubWriter) Write(_ context.Context, docID string, chunks []string) ([]*entity.Fragment, error) {
	frags := make([]*entity.Fragment, len(chunks))
	for i, text := range chunks {
		f, _ := entity.NewFragment(docID, text, len(text), i)
		frags[i] = f
	}
	return frags, nil
}

// ===================== helpers =====================

func noop(h http.Handler) http.Handler { return h }

func newTestIngestUC(t *testing.T) *ingest.IngestUseCase {
	t.Helper()
	ch, err := transform.NewChunker(512, 64)
	require.NoError(t, err)
	log := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	return ingest.NewIngestUseCase(
		stubLoader{}, transform.NewCleaner(), ch,
		stubBatchEmbedder{}, stubVectorStore{}, stubWriter{}, log,
	)
}

func ingestRouter(t *testing.T) http.Handler {
	t.Helper()
	return handler.NewRouter(newTestIngestUC(t), nil, noop, noop)
}

func doPost(t *testing.T, router http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

// ===================== tests =====================

func TestIngestHandler_Created(t *testing.T) {
	rr := doPost(t, ingestRouter(t), "/v1/documents", dto.IngestRequest{
		Title:   "My Doc",
		Content: "Hello world content here.",
		Source:  "test",
	})

	assert.Equal(t, http.StatusCreated, rr.Code)
	assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))

	var resp dto.IngestResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.DocumentID)
	assert.Greater(t, resp.FragmentCount, 0)
}

func TestIngestHandler_MissingTitle_400(t *testing.T) {
	rr := doPost(t, ingestRouter(t), "/v1/documents", dto.IngestRequest{
		Content: "some content",
	})

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Contains(t, resp.Error, "title")
}

func TestIngestHandler_MissingContent_400(t *testing.T) {
	rr := doPost(t, ingestRouter(t), "/v1/documents", dto.IngestRequest{
		Title: "Title",
	})
	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestIngestHandler_InvalidJSON_400(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/documents",
		bytes.NewReader([]byte(`{not json}`)))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	ingestRouter(t).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestIngestHandler_EmptyBody_400(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/documents",
		bytes.NewReader([]byte(`{}`)))
	rr := httptest.NewRecorder()
	ingestRouter(t).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}
