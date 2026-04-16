package load_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/etl/load"
	"github.com/LiXiaolong/echosoul/internal/etl/transform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- mock FragmentRepository ----------

type mockFragRepo struct {
	batches [][]*entity.Fragment // each SaveBatch call appends one batch
	err     error
}

func (m *mockFragRepo) SaveBatch(_ context.Context, frags []*entity.Fragment) error {
	if m.err != nil {
		return m.err
	}
	m.batches = append(m.batches, frags)
	return nil
}

func (m *mockFragRepo) FindByID(context.Context, string) (*entity.Fragment, error) { return nil, nil }
func (m *mockFragRepo) FindByDocumentID(context.Context, string) ([]*entity.Fragment, error) {
	return nil, nil
}
func (m *mockFragRepo) DeleteByDocumentID(context.Context, string) error { return nil }

// ---------- helper ----------

func newTestChunker(t *testing.T) *transform.Chunker {
	t.Helper()
	c, err := transform.NewChunker(512, 64)
	require.NoError(t, err)
	return c
}

// ---------- tests ----------

func TestWrite_OK(t *testing.T) {
	repo := &mockFragRepo{}
	writer := load.NewFragmentWriter(repo, newTestChunker(t))

	chunks := []string{"chunk zero", "chunk one", "chunk two"}
	frags, err := writer.Write(context.Background(), "doc-123", chunks)
	require.NoError(t, err)
	require.Len(t, frags, 3)

	require.Len(t, repo.batches, 1)
	saved := repo.batches[0]
	require.Len(t, saved, 3)

	for i, f := range saved {
		assert.NotEmpty(t, f.ID)
		assert.Equal(t, "doc-123", f.DocumentID)
		assert.Equal(t, chunks[i], f.Content)
		assert.Equal(t, i, f.Index)
		assert.Greater(t, f.TokenCount, 0, "fragment %d should have token count", i)
		assert.False(t, f.CreatedAt.IsZero())
	}

	// All IDs are unique.
	ids := make(map[string]bool)
	for _, f := range saved {
		assert.False(t, ids[f.ID], "duplicate fragment ID")
		ids[f.ID] = true
	}
}

func TestWrite_SingleChunk(t *testing.T) {
	repo := &mockFragRepo{}
	writer := load.NewFragmentWriter(repo, newTestChunker(t))

	frags, err := writer.Write(context.Background(), "doc-1", []string{"only chunk"})
	require.NoError(t, err)
	require.Len(t, frags, 1)

	require.Len(t, repo.batches, 1)
	assert.Len(t, repo.batches[0], 1)
	assert.Equal(t, 0, repo.batches[0][0].Index)
}

func TestWrite_Empty(t *testing.T) {
	repo := &mockFragRepo{}
	writer := load.NewFragmentWriter(repo, newTestChunker(t))

	frags, err := writer.Write(context.Background(), "doc-1", nil)
	require.NoError(t, err)
	assert.Nil(t, frags)
	assert.Empty(t, repo.batches, "SaveBatch should not be called for empty input")
}

func TestWrite_RepoError(t *testing.T) {
	repo := &mockFragRepo{err: errors.New("connection reset")}
	writer := load.NewFragmentWriter(repo, newTestChunker(t))

	_, err := writer.Write(context.Background(), "doc-1", []string{"chunk"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "connection reset")
}

func TestWrite_TokenCountAccuracy(t *testing.T) {
	ch := newTestChunker(t)
	repo := &mockFragRepo{}
	writer := load.NewFragmentWriter(repo, ch)

	text := "The quick brown fox jumps over the lazy dog."
	_, err := writer.Write(context.Background(), "doc-1", []string{text})
	require.NoError(t, err)

	frag := repo.batches[0][0]
	assert.Equal(t, ch.CountTokens(text), frag.TokenCount)
}

func TestWrite_PreservesOrder(t *testing.T) {
	repo := &mockFragRepo{}
	writer := load.NewFragmentWriter(repo, newTestChunker(t))

	chunks := []string{"first", "second", "third", "fourth", "fifth"}
	_, err := writer.Write(context.Background(), "doc-1", chunks)
	require.NoError(t, err)

	for i, f := range repo.batches[0] {
		assert.Equal(t, i, f.Index)
		assert.Equal(t, chunks[i], f.Content)
	}
}
