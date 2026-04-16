package ingest

import (
	"context"
	"fmt"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/domain/repository"
)

// Loader creates and persists a Document from raw input.
type Loader interface {
	Load(ctx context.Context, content, title, source string) (*entity.Document, error)
}

// DocumentLoader implements Loader backed by a DocumentRepository.
type DocumentLoader struct {
	repo repository.DocumentRepository
}

func NewDocumentLoader(repo repository.DocumentRepository) *DocumentLoader {
	return &DocumentLoader{repo: repo}
}

// compile-time check
var _ Loader = (*DocumentLoader)(nil)

func (l *DocumentLoader) Load(ctx context.Context, content, title, source string) (*entity.Document, error) {
	doc, err := entity.NewDocument(title, content, source)
	if err != nil {
		return nil, fmt.Errorf("new document: %w", err)
	}
	if err := l.repo.Save(ctx, doc); err != nil {
		return nil, fmt.Errorf("save document: %w", err)
	}
	return doc, nil
}
