package ingest

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	etlingest "github.com/LiXiaolong/echosoul/internal/etl/ingest"
	"github.com/LiXiaolong/echosoul/internal/etl/load"
	"github.com/LiXiaolong/echosoul/internal/etl/transform"
	"github.com/LiXiaolong/echosoul/internal/rag/embed"
	"github.com/LiXiaolong/echosoul/internal/rag/vector"
)

// IngestRequest holds the input for the ingest use case.
type IngestRequest struct {
	Title   string
	Content string
	Source  string
}

// IngestResult holds the output of a successful ingest.
type IngestResult struct {
	DocumentID    string
	FragmentCount int
	EmbeddingDim  int
}

// IngestUseCase orchestrates the full document ingestion pipeline:
// Load → Clean → Chunk → Embed → VectorStore.Upsert → Writer.
type IngestUseCase struct {
	loader   etlingest.Loader
	cleaner  *transform.Cleaner
	chunker  *transform.Chunker
	embedder embed.BatchEmbedder
	store    vector.VectorStore
	writer   load.Writer
	log      *slog.Logger
}

func NewIngestUseCase(
	loader etlingest.Loader,
	cleaner *transform.Cleaner,
	chunker *transform.Chunker,
	embedder embed.BatchEmbedder,
	store vector.VectorStore,
	writer load.Writer,
	log *slog.Logger,
) *IngestUseCase {
	return &IngestUseCase{
		loader:   loader,
		cleaner:  cleaner,
		chunker:  chunker,
		embedder: embedder,
		store:    store,
		writer:   writer,
		log:      log,
	}
}

func (u *IngestUseCase) Execute(ctx context.Context, req IngestRequest) (*IngestResult, error) {
	// Step 1: Persist initial Document.
	doc, err := u.loader.Load(ctx, req.Content, req.Title, req.Source)
	if err != nil {
		return nil, fmt.Errorf("load document: %w", err)
	}
	docID := doc.ID

	// Step 2: Clean text.
	cleaned := u.cleaner.Clean(req.Content)
	if cleaned == "" {
		u.log.WarnContext(ctx, "cleaned text is empty", "doc_id", docID)
		return &IngestResult{DocumentID: docID, FragmentCount: 0}, nil
	}

	// Step 3: Chunk.
	chunks := u.chunker.Chunk(cleaned)
	if len(chunks) == 0 {
		return &IngestResult{DocumentID: docID, FragmentCount: 0}, nil
	}

	// Step 4: Batch embed.
	vectors, err := u.embedder.EmbedBatch(ctx, chunks)
	if err != nil {
		return nil, fmt.Errorf("embed chunks (doc %s): %w", docID, err)
	}

	// Step 5: Persist fragment metadata to relational DB.
	// Writer returns the created Fragment entities with their real UUIDs,
	// which we need as keys for the Memory → Fragment link.
	frags, err := u.writer.Write(ctx, docID, chunks)
	if err != nil {
		return nil, fmt.Errorf("write fragments (doc %s): %w", docID, err)
	}

	// Step 6: Build Memory entities using real Fragment IDs, then upsert.
	memories := make([]*entity.Memory, len(frags))
	for i, vec := range vectors {
		m, err := entity.NewMemory(frags[i].ID, vec, "echosoul_memories")
		if err != nil {
			return nil, fmt.Errorf("new memory[%d] (doc %s): %w", i, docID, err)
		}
		memories[i] = m
	}

	if err := u.store.Upsert(ctx, memories); err != nil {
		return nil, fmt.Errorf("upsert vectors (doc %s): %w", docID, err)
	}

	dim := 0
	if len(vectors) > 0 {
		dim = len(vectors[0])
	}

	u.log.InfoContext(ctx, "ingest complete",
		"doc_id", docID,
		"fragments", len(chunks),
		"dim", dim,
	)

	return &IngestResult{
		DocumentID:    docID,
		FragmentCount: len(chunks),
		EmbeddingDim:  dim,
	}, nil
}
