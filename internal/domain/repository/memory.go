package repository

import (
	"context"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
)

// MemoryRepository persists and retrieves vectorised Memory entities.
// Implementations live in internal/rag/vector (backed by Milvus).
type MemoryRepository interface {
	Save(ctx context.Context, memories []*entity.Memory) error
	FindByDocumentID(ctx context.Context, documentID string) ([]*entity.Memory, error)
}
