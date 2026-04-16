package ingest_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/etl/transform"
	"github.com/LiXiaolong/echosoul/internal/usecase/ingest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ===================== mocks =====================

// --- Loader ---

type mockLoader struct {
	doc *entity.Document
	err error
}

func (m *mockLoader) Load(_ context.Context, content, title, source string) (*entity.Document, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.doc != nil {
		return m.doc, nil
	}
	d, _ := entity.NewDocument(title, content, source)
	return d, nil
}

// --- BatchEmbedder ---

type mockBatchEmbedder struct {
	vecs [][]float32
	err  error
}

func (m *mockBatchEmbedder) EmbedBatch(_ context.Context, texts []string) ([][]float32, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.vecs != nil {
		return m.vecs, nil
	}
	// Generate fake vectors matching input length.
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{float32(i) * 0.1, float32(i) * 0.2}
	}
	return out, nil
}

// --- VectorStore ---

type mockVectorStore struct {
	upserted []*entity.Memory
	err      error
}

func (m *mockVectorStore) Upsert(_ context.Context, mems []*entity.Memory) error {
	if m.err != nil {
		return m.err
	}
	m.upserted = append(m.upserted, mems...)
	return nil
}

func (m *mockVectorStore) Search(context.Context, []float32, int) ([]*entity.Memory, error) {
	return nil, nil
}

// --- Writer ---

type mockWriter struct {
	docID  string
	chunks []string
	err    error
}

func (m *mockWriter) Write(_ context.Context, docID string, chunks []string) ([]*entity.Fragment, error) {
	if m.err != nil {
		return nil, m.err
	}
	m.docID = docID
	m.chunks = chunks
	// Return fake fragments with stable IDs so Memory can reference them.
	frags := make([]*entity.Fragment, len(chunks))
	for i, text := range chunks {
		f, _ := entity.NewFragment(docID, text, len(text), i)
		frags[i] = f
	}
	return frags, nil
}

// ===================== helpers =====================

type deps struct {
	loader   *mockLoader
	embedder *mockBatchEmbedder
	store    *mockVectorStore
	writer   *mockWriter
	cleaner  *transform.Cleaner
	chunker  *transform.Chunker
}

func setup(t *testing.T) (*ingest.IngestUseCase, *deps) {
	t.Helper()
	ch, err := transform.NewChunker(512, 64)
	require.NoError(t, err)

	d := &deps{
		loader:   &mockLoader{},
		embedder: &mockBatchEmbedder{},
		store:    &mockVectorStore{},
		writer:   &mockWriter{},
		cleaner:  transform.NewCleaner(),
		chunker:  ch,
	}
	log := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	uc := ingest.NewIngestUseCase(d.loader, d.cleaner, d.chunker, d.embedder, d.store, d.writer, log)
	return uc, d
}

func req() ingest.IngestRequest {
	return ingest.IngestRequest{
		Title:   "Test Doc",
		Content: "The quick brown fox jumps over the lazy dog.",
		Source:  "unit-test",
	}
}

// ===================== tests =====================

func TestExecute_FullPipeline(t *testing.T) {
	uc, d := setup(t)

	result, err := uc.Execute(context.Background(), req())
	require.NoError(t, err)

	// Result populated.
	assert.NotEmpty(t, result.DocumentID)
	assert.Greater(t, result.FragmentCount, 0)
	assert.Equal(t, 2, result.EmbeddingDim, "mock embedder produces 2-dim vectors")

	// VectorStore received memories.
	assert.Len(t, d.store.upserted, result.FragmentCount)
	for _, m := range d.store.upserted {
		assert.NotEmpty(t, m.ID)
		assert.NotEmpty(t, m.FragmentID)
		assert.Len(t, m.Embedding, 2)
	}

	// Writer received the same doc ID and chunk count.
	assert.Equal(t, result.DocumentID, d.writer.docID)
	assert.Len(t, d.writer.chunks, result.FragmentCount)
}

func TestExecute_CleanedTextIsUsed(t *testing.T) {
	uc, d := setup(t)

	r := ingest.IngestRequest{
		Title:   "Dirty",
		Content: "  hello\u200B   world  \n\n\n  foo  ",
		Source:  "",
	}
	result, err := uc.Execute(context.Background(), r)
	require.NoError(t, err)
	assert.Greater(t, result.FragmentCount, 0)

	// Writer receives cleaned text (no zero-width, collapsed spaces).
	for _, chunk := range d.writer.chunks {
		assert.NotContains(t, chunk, "\u200B")
	}
}

func TestExecute_EmptyAfterClean(t *testing.T) {
	uc, _ := setup(t)

	r := ingest.IngestRequest{
		Title:   "Blank",
		Content: "  \u200B  \t  ",
		Source:  "",
	}
	result, err := uc.Execute(context.Background(), r)
	require.NoError(t, err)
	assert.Equal(t, 0, result.FragmentCount)
}

// ---------- error propagation at each step ----------

func TestExecute_LoaderError(t *testing.T) {
	uc, d := setup(t)
	d.loader.err = errors.New("validation failed")

	_, err := uc.Execute(context.Background(), req())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "load document")
}

func TestExecute_EmbedError(t *testing.T) {
	uc, d := setup(t)
	d.embedder.err = errors.New("api down")

	result, err := uc.Execute(context.Background(), req())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "embed chunks")
	assert.Nil(t, result)

	// Writer should NOT have been called.
	assert.Empty(t, d.writer.chunks)
}

func TestExecute_VectorStoreError(t *testing.T) {
	uc, d := setup(t)
	d.store.err = errors.New("milvus timeout")

	result, err := uc.Execute(context.Background(), req())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "upsert vectors")
	assert.Nil(t, result)
	// Writer runs before upsert now, so it WILL have chunks.
	assert.NotEmpty(t, d.writer.chunks)
}

func TestExecute_WriterError(t *testing.T) {
	uc, d := setup(t)
	d.writer.err = errors.New("sqlite locked")

	result, err := uc.Execute(context.Background(), req())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "write fragments")
	assert.Nil(t, result)

	// Writer runs before upsert now, so VectorStore should NOT have been called.
	assert.Empty(t, d.store.upserted)
}

// ---------- error message includes doc ID ----------

func TestExecute_ErrorIncludesDocID(t *testing.T) {
	uc, d := setup(t)
	d.embedder.err = errors.New("boom")

	_, err := uc.Execute(context.Background(), req())
	require.Error(t, err)
	// The error message should contain "doc" to help debugging.
	assert.Contains(t, err.Error(), "doc")
}

// ---------- ordering: steps run sequentially ----------

func TestExecute_StepOrder(t *testing.T) {
	var order []string

	loader := &orderLoader{order: &order}
	embedder := &orderEmbedder{order: &order}
	store := &orderStore{order: &order}
	writer := &orderWriter{order: &order}

	ch, _ := transform.NewChunker(512, 64)
	log := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	uc := ingest.NewIngestUseCase(loader, transform.NewCleaner(), ch, embedder, store, writer, log)

	_, err := uc.Execute(context.Background(), req())
	require.NoError(t, err)

	require.Len(t, order, 4)
	assert.Equal(t, "load", order[0])
	assert.Equal(t, "embed", order[1])
	assert.Equal(t, "write", order[2])
	assert.Equal(t, "upsert", order[3])
}

// --- order-tracking mocks ---

type orderLoader struct{ order *[]string }

func (m *orderLoader) Load(_ context.Context, content, title, source string) (*entity.Document, error) {
	*m.order = append(*m.order, "load")
	d, _ := entity.NewDocument(title, content, source)
	return d, nil
}

type orderEmbedder struct{ order *[]string }

func (m *orderEmbedder) EmbedBatch(_ context.Context, texts []string) ([][]float32, error) {
	*m.order = append(*m.order, "embed")
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{0.1}
	}
	return out, nil
}

type orderStore struct{ order *[]string }

func (m *orderStore) Upsert(context.Context, []*entity.Memory) error {
	*m.order = append(*m.order, "upsert")
	return nil
}
func (m *orderStore) Search(context.Context, []float32, int) ([]*entity.Memory, error) {
	return nil, nil
}

type orderWriter struct{ order *[]string }

func (m *orderWriter) Write(_ context.Context, docID string, chunks []string) ([]*entity.Fragment, error) {
	*m.order = append(*m.order, "write")
	frags := make([]*entity.Fragment, len(chunks))
	for i, text := range chunks {
		f, _ := entity.NewFragment(docID, text, len(text), i)
		frags[i] = f
	}
	return frags, nil
}
