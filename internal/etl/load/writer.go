package load

import (
	"context"
	"fmt"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/domain/repository"
	"github.com/LiXiaolong/echosoul/internal/etl/transform"
)

// Writer persists text chunks as Fragment entities and returns them
// (including their generated IDs) so callers can use the IDs downstream.
type Writer interface {
	Write(ctx context.Context, docID string, chunks []string) ([]*entity.Fragment, error)
}

// FragmentWriter implements Writer backed by a FragmentRepository.
type FragmentWriter struct {
	repo    repository.FragmentRepository
	chunker *transform.Chunker
}

func NewFragmentWriter(repo repository.FragmentRepository, chunker *transform.Chunker) *FragmentWriter {
	return &FragmentWriter{repo: repo, chunker: chunker}
}

var _ Writer = (*FragmentWriter)(nil)

func (w *FragmentWriter) Write(ctx context.Context, docID string, chunks []string) ([]*entity.Fragment, error) {
	if len(chunks) == 0 {
		return nil, nil
	}

	frags := make([]*entity.Fragment, 0, len(chunks))
	for i, text := range chunks {
		tokenCount := w.chunker.CountTokens(text)
		f, err := entity.NewFragment(docID, text, tokenCount, i)
		if err != nil {
			return nil, fmt.Errorf("new fragment[%d]: %w", i, err)
		}
		frags = append(frags, f)
	}

	if err := w.repo.SaveBatch(ctx, frags); err != nil {
		return nil, fmt.Errorf("save fragments: %w", err)
	}
	return frags, nil
}
