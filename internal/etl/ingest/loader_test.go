package ingest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/etl/ingest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- mock DocumentRepository ----------

type mockDocRepo struct {
	saved []*entity.Document
	err   error
}

func (m *mockDocRepo) Save(_ context.Context, doc *entity.Document) error {
	if m.err != nil {
		return m.err
	}
	m.saved = append(m.saved, doc)
	return nil
}

func (m *mockDocRepo) FindByID(context.Context, string) (*entity.Document, error) { return nil, nil }
func (m *mockDocRepo) FindAll(context.Context) ([]*entity.Document, error)        { return nil, nil }
func (m *mockDocRepo) Delete(context.Context, string) error                       { return nil }

// ---------- tests ----------

func TestLoad_OK(t *testing.T) {
	repo := &mockDocRepo{}
	loader := ingest.NewDocumentLoader(repo)

	doc, err := loader.Load(context.Background(), "hello world", "My Note", "obsidian")
	require.NoError(t, err)

	assert.NotEmpty(t, doc.ID)
	assert.Equal(t, "My Note", doc.Title)
	assert.Equal(t, "hello world", doc.Content)
	assert.Equal(t, "obsidian", doc.Source)
	assert.False(t, doc.CreatedAt.IsZero())

	require.Len(t, repo.saved, 1)
	assert.Equal(t, doc.ID, repo.saved[0].ID)
}

func TestLoad_EmptySource(t *testing.T) {
	repo := &mockDocRepo{}
	loader := ingest.NewDocumentLoader(repo)

	doc, err := loader.Load(context.Background(), "content", "title", "")
	require.NoError(t, err)
	assert.Equal(t, "", doc.Source)
}

func TestLoad_EmptyTitle_Rejected(t *testing.T) {
	repo := &mockDocRepo{}
	loader := ingest.NewDocumentLoader(repo)

	_, err := loader.Load(context.Background(), "content", "", "src")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "title")
	assert.Empty(t, repo.saved, "nothing should be saved on validation failure")
}

func TestLoad_EmptyContent_Rejected(t *testing.T) {
	repo := &mockDocRepo{}
	loader := ingest.NewDocumentLoader(repo)

	_, err := loader.Load(context.Background(), "", "title", "src")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "content")
}

func TestLoad_RepoSaveError(t *testing.T) {
	repo := &mockDocRepo{err: errors.New("disk full")}
	loader := ingest.NewDocumentLoader(repo)

	_, err := loader.Load(context.Background(), "content", "title", "src")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "disk full")
}
