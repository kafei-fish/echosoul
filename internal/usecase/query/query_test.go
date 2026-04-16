package query_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/infra/llm"
	"github.com/LiXiaolong/echosoul/internal/rag/embed"
	"github.com/LiXiaolong/echosoul/internal/rag/retrieval"
	"github.com/LiXiaolong/echosoul/internal/rag/vector"
	"github.com/LiXiaolong/echosoul/internal/usecase/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ===================== mocks =====================

// --- Embedder (for Retriever) ---

type mockEmbedder struct{ vec []float32 }

func (m *mockEmbedder) Embed(context.Context, string) ([]float32, error) {
	return m.vec, nil
}

// --- VectorStore (for Retriever) ---

type mockVectorStore struct{ memories []*entity.Memory }

func (m *mockVectorStore) Upsert(context.Context, []*entity.Memory) error { return nil }
func (m *mockVectorStore) Search(context.Context, []float32, int) ([]*entity.Memory, error) {
	return m.memories, nil
}

// --- FragmentRepo (for Retriever) ---

type mockFragRepo struct{ frags map[string]*entity.Fragment }

func (m *mockFragRepo) FindByID(_ context.Context, id string) (*entity.Fragment, error) {
	f, ok := m.frags[id]
	if !ok {
		return nil, errors.New("not found: " + id)
	}
	return f, nil
}

func (m *mockFragRepo) SaveBatch(context.Context, []*entity.Fragment) error        { return nil }
func (m *mockFragRepo) FindByDocumentID(context.Context, string) ([]*entity.Fragment, error) {
	return nil, nil
}
func (m *mockFragRepo) DeleteByDocumentID(context.Context, string) error { return nil }

// --- LLMClient ---

type mockLLM struct {
	answer string
	err    error
	got    []llm.Message // captured input
}

func (m *mockLLM) Complete(_ context.Context, msgs []llm.Message) (string, error) {
	m.got = msgs
	return m.answer, m.err
}

// --- failing Retriever dependencies ---

type failEmbedder struct{}

func (failEmbedder) Embed(context.Context, string) ([]float32, error) {
	return nil, errors.New("embed down")
}

// ===================== helpers =====================

func buildRetriever(frags map[string]*entity.Fragment, memories []*entity.Memory) *retrieval.Retriever {
	return retrieval.NewRetriever(
		&mockEmbedder{vec: []float32{0.1, 0.2}},
		&mockVectorStore{memories: memories},
		&mockFragRepo{frags: frags},
	)
}

func buildRetrieverEmpty() *retrieval.Retriever {
	return retrieval.NewRetriever(
		&mockEmbedder{vec: []float32{0.1}},
		&mockVectorStore{memories: nil},
		&mockFragRepo{frags: map[string]*entity.Fragment{}},
	)
}

func buildRetrieverFailing() *retrieval.Retriever {
	return retrieval.NewRetriever(
		failEmbedder{},
		&mockVectorStore{},
		&mockFragRepo{frags: map[string]*entity.Fragment{}},
	)
}

// Convenience interfaces to prove mock types satisfy them.
var (
	_ embed.Embedder   = (*mockEmbedder)(nil)
	_ vector.VectorStore = (*mockVectorStore)(nil)
	_ llm.LLMClient   = (*mockLLM)(nil)
)

// ===================== tests =====================

func TestExecute_FullPipeline(t *testing.T) {
	frags := map[string]*entity.Fragment{
		"f1": {ID: "f1", Content: "Go is compiled."},
		"f2": {ID: "f2", Content: "Go was created by Google."},
	}
	memories := []*entity.Memory{
		{FragmentID: "f1"},
		{FragmentID: "f2"},
	}
	r := buildRetriever(frags, memories)
	l := &mockLLM{answer: "Go is a compiled language created by Google."}
	pb := retrieval.NewPromptBuilder()

	uc := query.NewQueryUseCase(r, pb, l)
	result, err := uc.Execute(context.Background(), query.QueryRequest{
		Question: "What is Go?",
		TopK:     5,
	})
	require.NoError(t, err)

	assert.Equal(t, "Go is a compiled language created by Google.", result.Answer)
	assert.ElementsMatch(t, []string{"f1", "f2"}, result.Sources)
	assert.GreaterOrEqual(t, result.LatencyMs, int64(0))

	// LLM received exactly 1 user message containing the prompt.
	require.Len(t, l.got, 1)
	assert.Equal(t, "user", l.got[0].Role)
	assert.Contains(t, l.got[0].Content, "What is Go?")
	assert.Contains(t, l.got[0].Content, "Go is compiled.")
}

func TestExecute_DefaultTopK(t *testing.T) {
	r := buildRetrieverEmpty()
	l := &mockLLM{}
	uc := query.NewQueryUseCase(r, retrieval.NewPromptBuilder(), l)

	result, err := uc.Execute(context.Background(), query.QueryRequest{
		Question: "hi",
		// TopK not set → should default to 5
	})
	require.NoError(t, err)
	assert.NotNil(t, result)
}

func TestExecute_EmptyRecall_CircuitBreaker(t *testing.T) {
	r := buildRetrieverEmpty()
	l := &mockLLM{answer: "should NOT be called"}
	uc := query.NewQueryUseCase(r, retrieval.NewPromptBuilder(), l)

	result, err := uc.Execute(context.Background(), query.QueryRequest{
		Question: "anything",
		TopK:     3,
	})
	require.NoError(t, err)

	assert.Contains(t, result.Answer, "抱歉")
	assert.Nil(t, result.Sources)
	assert.GreaterOrEqual(t, result.LatencyMs, int64(0))

	// LLM must NOT have been invoked.
	assert.Nil(t, l.got, "LLM should not be called when recall is empty")
}

func TestExecute_RetrieverError(t *testing.T) {
	r := buildRetrieverFailing()
	l := &mockLLM{}
	uc := query.NewQueryUseCase(r, retrieval.NewPromptBuilder(), l)

	_, err := uc.Execute(context.Background(), query.QueryRequest{Question: "q", TopK: 3})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "retrieve")
	assert.Nil(t, l.got, "LLM should not be called on retriever error")
}

func TestExecute_LLMError(t *testing.T) {
	frags := map[string]*entity.Fragment{
		"f1": {ID: "f1", Content: "text"},
	}
	memories := []*entity.Memory{{FragmentID: "f1"}}
	r := buildRetriever(frags, memories)
	l := &mockLLM{err: errors.New("rate limited")}
	uc := query.NewQueryUseCase(r, retrieval.NewPromptBuilder(), l)

	_, err := uc.Execute(context.Background(), query.QueryRequest{Question: "q", TopK: 3})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "llm complete")
}

func TestExecute_SingleFragment(t *testing.T) {
	frags := map[string]*entity.Fragment{
		"f1": {ID: "f1", Content: "only one"},
	}
	memories := []*entity.Memory{{FragmentID: "f1"}}
	r := buildRetriever(frags, memories)
	l := &mockLLM{answer: "answer"}
	uc := query.NewQueryUseCase(r, retrieval.NewPromptBuilder(), l)

	result, err := uc.Execute(context.Background(), query.QueryRequest{Question: "q"})
	require.NoError(t, err)
	assert.Equal(t, []string{"f1"}, result.Sources)
}
