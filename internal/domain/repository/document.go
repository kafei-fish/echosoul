package repository

import (
	"context"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
)

// DocumentRepository persists and retrieves Document entities.
type DocumentRepository interface {
	Save(ctx context.Context, doc *entity.Document) error
	FindByID(ctx context.Context, id string) (*entity.Document, error)
	FindAll(ctx context.Context) ([]*entity.Document, error)
	Delete(ctx context.Context, id string) error
}
