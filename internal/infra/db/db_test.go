package db_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	infradb "github.com/LiXiaolong/echosoul/internal/infra/db"
	pkgerrors "github.com/LiXiaolong/echosoul/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- helpers ----------

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "test.db")
	d, err := infradb.NewSQLiteDB(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	return d
}

func seedDocument(t *testing.T, repo *infradb.DocumentRepoSQLite) *entity.Document {
	t.Helper()
	doc, err := entity.NewDocument("Test Title", "Test content body", "unit-test")
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), doc))
	return doc
}

// ---------- NewSQLiteDB ----------

func TestNewSQLiteDB_OK(t *testing.T) {
	d := openTestDB(t)
	assert.NotNil(t, d)
}

func TestNewSQLiteDB_BadPath(t *testing.T) {
	_, err := infradb.NewSQLiteDB("/nonexistent/dir/test.db")
	assert.Error(t, err)
}

// ---------- DocumentRepoSQLite ----------

func TestDocumentRepo_SaveAndFindByID(t *testing.T) {
	d := openTestDB(t)
	repo := infradb.NewDocumentRepo(d)

	doc := seedDocument(t, repo)

	got, err := repo.FindByID(context.Background(), doc.ID)
	require.NoError(t, err)

	assert.Equal(t, doc.ID, got.ID)
	assert.Equal(t, doc.Title, got.Title)
	assert.Equal(t, doc.Content, got.Content)
	assert.Equal(t, doc.Source, got.Source)
	assert.WithinDuration(t, doc.CreatedAt, got.CreatedAt, time.Millisecond)
	assert.WithinDuration(t, doc.UpdatedAt, got.UpdatedAt, time.Millisecond)
}

func TestDocumentRepo_SaveUpsert(t *testing.T) {
	d := openTestDB(t)
	repo := infradb.NewDocumentRepo(d)
	doc := seedDocument(t, repo)

	// Update title and save again.
	doc.Title = "Updated Title"
	doc.UpdatedAt = time.Now()
	require.NoError(t, repo.Save(context.Background(), doc))

	got, err := repo.FindByID(context.Background(), doc.ID)
	require.NoError(t, err)
	assert.Equal(t, "Updated Title", got.Title)
}

func TestDocumentRepo_FindByID_NotFound(t *testing.T) {
	d := openTestDB(t)
	repo := infradb.NewDocumentRepo(d)

	_, err := repo.FindByID(context.Background(), "nonexistent")
	assert.True(t, pkgerrors.IsNotFound(err))
}

func TestDocumentRepo_FindAll(t *testing.T) {
	d := openTestDB(t)
	repo := infradb.NewDocumentRepo(d)

	// Empty table.
	docs, err := repo.FindAll(context.Background())
	require.NoError(t, err)
	assert.Empty(t, docs)

	// Seed two documents.
	seedDocument(t, repo)
	seedDocument(t, repo)

	docs, err = repo.FindAll(context.Background())
	require.NoError(t, err)
	assert.Len(t, docs, 2)
}

func TestDocumentRepo_Delete(t *testing.T) {
	d := openTestDB(t)
	repo := infradb.NewDocumentRepo(d)
	doc := seedDocument(t, repo)

	require.NoError(t, repo.Delete(context.Background(), doc.ID))

	_, err := repo.FindByID(context.Background(), doc.ID)
	assert.True(t, pkgerrors.IsNotFound(err))
}

func TestDocumentRepo_Delete_NotFound(t *testing.T) {
	d := openTestDB(t)
	repo := infradb.NewDocumentRepo(d)

	err := repo.Delete(context.Background(), "nonexistent")
	assert.True(t, pkgerrors.IsNotFound(err))
}

// ---------- FragmentRepoSQLite ----------

func TestFragmentRepo_SaveBatchAndFindByDocumentID(t *testing.T) {
	d := openTestDB(t)
	docRepo := infradb.NewDocumentRepo(d)
	fragRepo := infradb.NewFragmentRepo(d)

	doc := seedDocument(t, docRepo)

	f0, err := entity.NewFragment(doc.ID, "chunk zero", 50, 0)
	require.NoError(t, err)
	f1, err := entity.NewFragment(doc.ID, "chunk one", 60, 1)
	require.NoError(t, err)

	require.NoError(t, fragRepo.SaveBatch(context.Background(), []*entity.Fragment{f0, f1}))

	frags, err := fragRepo.FindByDocumentID(context.Background(), doc.ID)
	require.NoError(t, err)
	require.Len(t, frags, 2)

	// Ordered by idx.
	assert.Equal(t, 0, frags[0].Index)
	assert.Equal(t, 1, frags[1].Index)
	assert.Equal(t, "chunk zero", frags[0].Content)
	assert.Equal(t, 50, frags[0].TokenCount)
}

func TestFragmentRepo_FindByID(t *testing.T) {
	d := openTestDB(t)
	docRepo := infradb.NewDocumentRepo(d)
	fragRepo := infradb.NewFragmentRepo(d)

	doc := seedDocument(t, docRepo)
	f, _ := entity.NewFragment(doc.ID, "some text", 10, 0)
	require.NoError(t, fragRepo.SaveBatch(context.Background(), []*entity.Fragment{f}))

	got, err := fragRepo.FindByID(context.Background(), f.ID)
	require.NoError(t, err)
	assert.Equal(t, f.ID, got.ID)
	assert.Equal(t, "some text", got.Content)
}

func TestFragmentRepo_FindByID_NotFound(t *testing.T) {
	d := openTestDB(t)
	fragRepo := infradb.NewFragmentRepo(d)

	_, err := fragRepo.FindByID(context.Background(), "nonexistent")
	assert.True(t, pkgerrors.IsNotFound(err))
}

func TestFragmentRepo_SaveBatch_Empty(t *testing.T) {
	d := openTestDB(t)
	fragRepo := infradb.NewFragmentRepo(d)

	assert.NoError(t, fragRepo.SaveBatch(context.Background(), nil))
}

func TestFragmentRepo_FindByDocumentID_Empty(t *testing.T) {
	d := openTestDB(t)
	fragRepo := infradb.NewFragmentRepo(d)

	frags, err := fragRepo.FindByDocumentID(context.Background(), "no-such-doc")
	require.NoError(t, err)
	assert.Empty(t, frags)
}

func TestFragmentRepo_DeleteByDocumentID(t *testing.T) {
	d := openTestDB(t)
	docRepo := infradb.NewDocumentRepo(d)
	fragRepo := infradb.NewFragmentRepo(d)

	doc := seedDocument(t, docRepo)
	f, _ := entity.NewFragment(doc.ID, "text", 10, 0)
	require.NoError(t, fragRepo.SaveBatch(context.Background(), []*entity.Fragment{f}))

	require.NoError(t, fragRepo.DeleteByDocumentID(context.Background(), doc.ID))

	frags, err := fragRepo.FindByDocumentID(context.Background(), doc.ID)
	require.NoError(t, err)
	assert.Empty(t, frags)
}

func TestFragmentRepo_DeleteByDocumentID_NotFound(t *testing.T) {
	d := openTestDB(t)
	fragRepo := infradb.NewFragmentRepo(d)

	err := fragRepo.DeleteByDocumentID(context.Background(), "nonexistent")
	assert.True(t, pkgerrors.IsNotFound(err))
}

// ---------- CASCADE ----------

func TestFragmentRepo_CascadeDeleteOnDocumentRemoval(t *testing.T) {
	d := openTestDB(t)
	docRepo := infradb.NewDocumentRepo(d)
	fragRepo := infradb.NewFragmentRepo(d)

	doc := seedDocument(t, docRepo)
	f, _ := entity.NewFragment(doc.ID, "chunk", 10, 0)
	require.NoError(t, fragRepo.SaveBatch(context.Background(), []*entity.Fragment{f}))

	// Deleting the parent document should cascade-delete its fragments.
	require.NoError(t, docRepo.Delete(context.Background(), doc.ID))

	frags, err := fragRepo.FindByDocumentID(context.Background(), doc.ID)
	require.NoError(t, err)
	assert.Empty(t, frags)
}
