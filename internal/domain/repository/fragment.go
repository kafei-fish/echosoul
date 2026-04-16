package repository

import (
	"context"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
)

// FragmentRepository persists and retrieves Fragment entities in batch.
type FragmentRepository interface {
	SaveBatch(ctx context.Context, fragments []*entity.Fragment) error
	FindByID(ctx context.Context, id string) (*entity.Fragment, error)
	FindByDocumentID(ctx context.Context, documentID string) ([]*entity.Fragment, error)
	DeleteByDocumentID(ctx context.Context, documentID string) error
}
