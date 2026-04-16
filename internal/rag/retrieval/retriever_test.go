package retrieval_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/rag/retrieval"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- mock Embedder ----------

type mockEmbedder struct {
	vec []float32
	err error
}

func (m *mockEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return m.vec, m.err
}

// ---------- mock VectorStore ----------

type mockVectorStore struct {
	memories []*entity.Memory
	err      error
	gotVec   []float32
	gotTopK  int
}

func (m *mockVectorStore) Upsert(context.Context, []*entity.Memory) error { return nil }

func (m *mockVectorStore) Search(_ context.Context, vec []float32, topK int) ([]*entity.Memory, error) {
	m.gotVec = vec
	m.gotTopK = topK
	return m.memories, m.err
}

// ---------- mock FragmentRepository ----------

type mockFragRepo struct {
	frags map[string]*entity.Fragment // id → fragment
	err   error
	calls []string // IDs passed to FindByID
}

func (m *mockFragRepo) FindByID(_ context.Context, id string) (*entity.Fragment, error) {
	m.calls = append(m.calls, id)
	if m.err != nil {
		return nil, m.err
	}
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

// ---------- helper ----------

func frag(id, content string) *entity.Fragment {
	return &entity.Fragment{ID: id, DocumentID: "doc-1", Content: content, TokenCount: 5, Index: 0}
}

func mem(fragID string) *entity.Memory {
	return &entity.Memory{ID: "mem-" + fragID, FragmentID: fragID, CollectionName: "test"}
}

// ---------- Retrieve ----------

func TestRetrieve_OK(t *testing.T) {
	embedder := &mockEmbedder{vec: []float32{0.1, 0.2}}
	store := &mockVectorStore{memories: []*entity.Memory{mem("f1"), mem("f2")}}
	repo := &mockFragRepo{frags: map[string]*entity.Fragment{
		"f1": frag("f1", "Hello"),
		"f2": frag("f2", "World"),
	}}

	r := retrieval.NewRetriever(embedder, store, repo)
	frags, err := r.Retrieve(context.Background(), "test question", 5)
	require.NoError(t, err)
	require.Len(t, frags, 2)

	assert.Equal(t, "Hello", frags[0].Content)
	assert.Equal(t, "World", frags[1].Content)

	// VectorStore received the embedded vector and topK.
	assert.Equal(t, []float32{0.1, 0.2}, store.gotVec)
	assert.Equal(t, 5, store.gotTopK)
}

func TestRetrieve_DeduplicatesFragmentIDs(t *testing.T) {
	embedder := &mockEmbedder{vec: []float32{0.1}}
	// Two memories pointing to the same fragment.
	store := &mockVectorStore{memories: []*entity.Memory{mem("f1"), mem("f1")}}
	repo := &mockFragRepo{frags: map[string]*entity.Fragment{
		"f1": frag("f1", "Hello"),
	}}

	r := retrieval.NewRetriever(embedder, store, repo)
	frags, err := r.Retrieve(context.Background(), "q", 5)
	require.NoError(t, err)
	assert.Len(t, frags, 1, "duplicate fragment_id should be de-duplicated")
	assert.Equal(t, []string{"f1"}, repo.calls, "FindByID should be called only once for duplicates")
}

func TestRetrieve_EmptyResults(t *testing.T) {
	embedder := &mockEmbedder{vec: []float32{0.1}}
	store := &mockVectorStore{memories: nil}
	repo := &mockFragRepo{frags: map[string]*entity.Fragment{}}

	r := retrieval.NewRetriever(embedder, store, repo)
	frags, err := r.Retrieve(context.Background(), "q", 5)
	require.NoError(t, err)
	assert.Nil(t, frags)
}

func TestRetrieve_EmbedError(t *testing.T) {
	embedder := &mockEmbedder{err: errors.New("api down")}
	store := &mockVectorStore{}
	repo := &mockFragRepo{}

	r := retrieval.NewRetriever(embedder, store, repo)
	_, err := r.Retrieve(context.Background(), "q", 5)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "embed question")
}

func TestRetrieve_SearchError(t *testing.T) {
	embedder := &mockEmbedder{vec: []float32{0.1}}
	store := &mockVectorStore{err: errors.New("timeout")}
	repo := &mockFragRepo{}

	r := retrieval.NewRetriever(embedder, store, repo)
	_, err := r.Retrieve(context.Background(), "q", 5)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "vector search")
}

func TestRetrieve_FragmentLookupError(t *testing.T) {
	embedder := &mockEmbedder{vec: []float32{0.1}}
	store := &mockVectorStore{memories: []*entity.Memory{mem("f1")}}
	repo := &mockFragRepo{err: errors.New("db gone")}

	r := retrieval.NewRetriever(embedder, store, repo)
	_, err := r.Retrieve(context.Background(), "q", 5)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "find fragment")
}
