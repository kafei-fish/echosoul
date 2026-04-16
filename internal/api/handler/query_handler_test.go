package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/api/dto"
	"github.com/LiXiaolong/echosoul/internal/api/handler"
	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/infra/llm"
	"github.com/LiXiaolong/echosoul/internal/rag/retrieval"
	"github.com/LiXiaolong/echosoul/internal/usecase/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ===================== stubs for QueryUseCase =====================

type stubEmbedder struct{}

func (stubEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return []float32{0.1, 0.2}, nil
}

type stubFragRepo struct{ frags map[string]*entity.Fragment }

func (s stubFragRepo) FindByID(_ context.Context, id string) (*entity.Fragment, error) {
	f, ok := s.frags[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return f, nil
}
func (stubFragRepo) SaveBatch(_ context.Context, _ []*entity.Fragment) error { return nil }
func (stubFragRepo) FindByDocumentID(_ context.Context, _ string) ([]*entity.Fragment, error) {
	return nil, nil
}
func (stubFragRepo) DeleteByDocumentID(_ context.Context, _ string) error { return nil }

type stubLLM struct{ answer string }

func (s stubLLM) Complete(_ context.Context, _ []llm.Message) (string, error) {
	return s.answer, nil
}

type stubVectorStoreWithResults struct{ memories []*entity.Memory }

func (s *stubVectorStoreWithResults) Upsert(_ context.Context, _ []*entity.Memory) error {
	return nil
}
func (s *stubVectorStoreWithResults) Search(_ context.Context, _ []float32, _ int) ([]*entity.Memory, error) {
	return s.memories, nil
}

// ===================== helpers =====================

func newTestQueryUC(t *testing.T) *query.QueryUseCase {
	t.Helper()
	frags := map[string]*entity.Fragment{
		"f1": {ID: "f1", Content: "Hello fragment."},
	}
	vs := &stubVectorStoreWithResults{memories: []*entity.Memory{{FragmentID: "f1"}}}
	r := retrieval.NewRetriever(stubEmbedder{}, vs, stubFragRepo{frags: frags})
	pb := retrieval.NewPromptBuilder()
	return query.NewQueryUseCase(r, pb, stubLLM{answer: "Mock answer"})
}

func queryRouter(t *testing.T) http.Handler {
	t.Helper()
	return handler.NewRouter(nil, newTestQueryUC(t), noop, noop)
}

// ===================== tests =====================

func TestQueryHandler_OK(t *testing.T) {
	rr := doPost(t, queryRouter(t), "/v1/query", dto.QueryRequest{
		Question: "What is EchoSoul?",
	})

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))

	var resp dto.QueryResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "Mock answer", resp.Answer)
	assert.Contains(t, resp.Sources, "f1")
	assert.GreaterOrEqual(t, resp.LatencyMs, int64(0))
}

func TestQueryHandler_MissingQuestion_400(t *testing.T) {
	rr := doPost(t, queryRouter(t), "/v1/query", dto.QueryRequest{})

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp dto.ErrorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Contains(t, resp.Error, "question")
}

func TestQueryHandler_InvalidJSON_400(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/query",
		bytes.NewReader([]byte(`not json`)))
	rr := httptest.NewRecorder()
	queryRouter(t).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestQueryHandler_DefaultsApplied(t *testing.T) {
	rr := doPost(t, queryRouter(t), "/v1/query", map[string]any{
		"question": "test",
		"top_k":    0,
	})
	assert.Equal(t, http.StatusOK, rr.Code)
}

// ===================== routing =====================

func TestHealthEndpoint(t *testing.T) {
	r := handler.NewRouter(nil, nil, noop, noop)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "ok", body["status"])
}

func TestRouting_MethodNotAllowed(t *testing.T) {
	r := handler.NewRouter(newTestIngestUC(t), newTestQueryUC(t), noop, noop)
	req := httptest.NewRequest(http.MethodGet, "/v1/documents", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rr.Code)
}

func TestRouting_NotFound(t *testing.T) {
	r := handler.NewRouter(nil, nil, noop, noop)
	req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}
