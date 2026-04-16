package vector

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/infra/vectorstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- mock ----------

type mockMilvusClient struct {
	ensured        map[string]int            // collection → dim
	insertedVecs   [][]float32
	insertedPays   []map[string]any
	insertedCol    string
	searchResults  []vectorstore.SearchResult // canned response
	returnErr      error
}

func newMock() *mockMilvusClient {
	return &mockMilvusClient{ensured: make(map[string]int)}
}

func (m *mockMilvusClient) EnsureCollection(_ context.Context, name string, dim int) error {
	if m.returnErr != nil {
		return m.returnErr
	}
	m.ensured[name] = dim
	return nil
}

func (m *mockMilvusClient) Insert(_ context.Context, name string, vecs [][]float32, pays []map[string]any) error {
	if m.returnErr != nil {
		return m.returnErr
	}
	m.insertedCol = name
	m.insertedVecs = vecs
	m.insertedPays = pays
	return nil
}

func (m *mockMilvusClient) Search(_ context.Context, _ string, _ []float32, _ int) ([]vectorstore.SearchResult, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	return m.searchResults, nil
}

// ---------- helpers ----------

func makeMemory(t *testing.T, fragID string, vec []float32) *entity.Memory {
	t.Helper()
	m, err := entity.NewMemory(fragID, vec, "test_col")
	require.NoError(t, err)
	return m
}

// ---------- Upsert ----------

func TestUpsert_OK(t *testing.T) {
	mock := newMock()
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	m1 := makeMemory(t, "frag-1", []float32{0.1, 0.2, 0.3})
	m2 := makeMemory(t, "frag-2", []float32{0.4, 0.5, 0.6})

	err := store.Upsert(context.Background(), []*entity.Memory{m1, m2})
	require.NoError(t, err)

	// Collection was ensured.
	assert.Equal(t, 3, mock.ensured["echosoul"])

	// Vectors extracted correctly.
	require.Len(t, mock.insertedVecs, 2)
	assert.InDelta(t, 0.1, float64(mock.insertedVecs[0][0]), 1e-6)
	assert.InDelta(t, 0.4, float64(mock.insertedVecs[1][0]), 1e-6)

	// Payloads packed correctly.
	require.Len(t, mock.insertedPays, 2)
	assert.Equal(t, m1.ID, mock.insertedPays[0]["memory_id"])
	assert.Equal(t, "frag-1", mock.insertedPays[0]["fragment_id"])
	assert.NotEmpty(t, mock.insertedPays[0]["created_at"])

	assert.Equal(t, m2.ID, mock.insertedPays[1]["memory_id"])
	assert.Equal(t, "frag-2", mock.insertedPays[1]["fragment_id"])

	// Collection name passed through.
	assert.Equal(t, "echosoul", mock.insertedCol)
}

func TestUpsert_Empty(t *testing.T) {
	mock := newMock()
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	err := store.Upsert(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, mock.ensured, "should not call EnsureCollection for empty input")
}

func TestUpsert_EnsureCollectionError(t *testing.T) {
	mock := newMock()
	mock.returnErr = errors.New("connection refused")
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	err := store.Upsert(context.Background(), []*entity.Memory{makeMemory(t, "f", []float32{1})})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "ensure collection")
}

func TestUpsert_InsertError(t *testing.T) {
	mock := newMock()
	store := NewMilvusVectorStore(mock, "echosoul", 3)
	// Fail only on insert, not ensure.
	store2 := NewMilvusVectorStore(&insertFailMock{base: mock}, "echosoul", 3)

	err := store2.Upsert(context.Background(), []*entity.Memory{makeMemory(t, "f", []float32{1})})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "insert")

	_ = store // suppress unused
}

type insertFailMock struct {
	base *mockMilvusClient
}

func (m *insertFailMock) EnsureCollection(ctx context.Context, name string, dim int) error {
	return m.base.EnsureCollection(ctx, name, dim)
}
func (m *insertFailMock) Insert(context.Context, string, [][]float32, []map[string]any) error {
	return errors.New("disk full")
}
func (m *insertFailMock) Search(ctx context.Context, n string, v []float32, k int) ([]vectorstore.SearchResult, error) {
	return m.base.Search(ctx, n, v, k)
}

// ---------- Search ----------

func TestSearch_OK(t *testing.T) {
	now := time.Now().Truncate(time.Millisecond)
	mock := newMock()
	mock.searchResults = []vectorstore.SearchResult{
		{
			ID:    "milvus-pk-1",
			Score: 0.95,
			Payload: map[string]any{
				"memory_id":   "mem-1",
				"fragment_id": "frag-1",
				"created_at":  now.Format(time.RFC3339Nano),
			},
		},
		{
			ID:    "milvus-pk-2",
			Score: 0.80,
			Payload: map[string]any{
				"memory_id":   "mem-2",
				"fragment_id": "frag-2",
				"created_at":  now.Format(time.RFC3339Nano),
			},
		},
	}
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	memories, err := store.Search(context.Background(), []float32{0.1, 0.2, 0.3}, 5)
	require.NoError(t, err)
	require.Len(t, memories, 2)

	assert.Equal(t, "mem-1", memories[0].ID)
	assert.Equal(t, "frag-1", memories[0].FragmentID)
	assert.Equal(t, "echosoul", memories[0].CollectionName)
	assert.WithinDuration(t, now, memories[0].CreatedAt, time.Millisecond)

	assert.Equal(t, "mem-2", memories[1].ID)
	assert.Equal(t, "frag-2", memories[1].FragmentID)
}

func TestSearch_EmptyResults(t *testing.T) {
	mock := newMock()
	mock.searchResults = nil
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	memories, err := store.Search(context.Background(), []float32{0.1}, 5)
	require.NoError(t, err)
	assert.Empty(t, memories)
}

func TestSearch_MissingPayloadFields(t *testing.T) {
	mock := newMock()
	mock.searchResults = []vectorstore.SearchResult{
		{ID: "pk-1", Score: 0.5, Payload: map[string]any{}},
	}
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	memories, err := store.Search(context.Background(), []float32{0.1}, 1)
	require.NoError(t, err)
	require.Len(t, memories, 1)

	// Missing fields default to zero values, no panic.
	assert.Empty(t, memories[0].ID)
	assert.Empty(t, memories[0].FragmentID)
	assert.True(t, memories[0].CreatedAt.IsZero())
}

func TestSearch_Error(t *testing.T) {
	mock := newMock()
	mock.returnErr = errors.New("timeout")
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	_, err := store.Search(context.Background(), []float32{0.1}, 5)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timeout")
}

// ---------- MemoryRepository.Save delegates to Upsert ----------

func TestSave_DelegatesToUpsert(t *testing.T) {
	mock := newMock()
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	m := makeMemory(t, "frag-1", []float32{0.1, 0.2, 0.3})
	err := store.Save(context.Background(), []*entity.Memory{m})
	require.NoError(t, err)

	require.Len(t, mock.insertedVecs, 1)
	assert.Equal(t, m.ID, mock.insertedPays[0]["memory_id"])
}

// ---------- MemoryRepository.FindByDocumentID ----------

func TestFindByDocumentID_ReturnsNil(t *testing.T) {
	store := NewMilvusVectorStore(newMock(), "echosoul", 3)

	memories, err := store.FindByDocumentID(context.Background(), "doc-1")
	require.NoError(t, err)
	assert.Nil(t, memories)
}

// ---------- payload roundtrip ----------

func TestPayloadRoundtrip(t *testing.T) {
	mock := newMock()
	store := NewMilvusVectorStore(mock, "echosoul", 3)

	original := makeMemory(t, "frag-abc", []float32{0.1, 0.2, 0.3})

	// Upsert stores the payload.
	require.NoError(t, store.Upsert(context.Background(), []*entity.Memory{original}))

	// Simulate search returning the same payload.
	mock.searchResults = []vectorstore.SearchResult{
		{ID: "pk-1", Score: 0.99, Payload: mock.insertedPays[0]},
	}

	memories, err := store.Search(context.Background(), []float32{0.1, 0.2, 0.3}, 1)
	require.NoError(t, err)
	require.Len(t, memories, 1)

	assert.Equal(t, original.ID, memories[0].ID)
	assert.Equal(t, original.FragmentID, memories[0].FragmentID)
	assert.WithinDuration(t, original.CreatedAt, memories[0].CreatedAt, time.Millisecond)
}
