package vector

import (
	"context"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
)

// VectorStore stores and retrieves vectorised Memory entities.
type VectorStore interface {
	Upsert(ctx context.Context, memories []*entity.Memory) error
	Search(ctx context.Context, vec []float32, topK int) ([]*entity.Memory, error)
}
