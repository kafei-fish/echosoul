package vector

import (
	"context"
	"fmt"
	"time"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/domain/repository"
	"github.com/LiXiaolong/echosoul/internal/infra/vectorstore"
)

// compile-time interface checks
var (
	_ VectorStore              = (*MilvusVectorStore)(nil)
	_ repository.MemoryRepository = (*MilvusVectorStore)(nil)
)

// milvusClient is the subset of vectorstore.MilvusClient methods we use.
// Defined as an interface so tests can inject a mock without starting Milvus.
type milvusClient interface {
	EnsureCollection(ctx context.Context, name string, dim int) error
	Insert(ctx context.Context, name string, vectors [][]float32, payloads []map[string]any) error
	Search(ctx context.Context, name string, vec []float32, topK int) ([]vectorstore.SearchResult, error)
}

// MilvusVectorStore adapts infra/vectorstore.MilvusClient to the VectorStore
// and MemoryRepository interfaces, handling entity ↔ payload conversion.
type MilvusVectorStore struct {
	client         milvusClient
	collectionName string
	dim            int
}

// NewMilvusVectorStore creates a store that writes to the given Milvus collection.
func NewMilvusVectorStore(client milvusClient, collectionName string, dim int) *MilvusVectorStore {
	return &MilvusVectorStore{
		client:         client,
		collectionName: collectionName,
		dim:            dim,
	}
}

// ---------- VectorStore ----------

func (s *MilvusVectorStore) Upsert(ctx context.Context, memories []*entity.Memory) error {
	if len(memories) == 0 {
		return nil
	}

	if err := s.client.EnsureCollection(ctx, s.collectionName, s.dim); err != nil {
		return fmt.Errorf("ensure collection: %w", err)
	}

	vectors := make([][]float32, len(memories))
	payloads := make([]map[string]any, len(memories))
	for i, m := range memories {
		vectors[i] = m.Embedding
		payloads[i] = map[string]any{
			"memory_id":   m.ID,
			"fragment_id": m.FragmentID,
			"created_at":  m.CreatedAt.Format(time.RFC3339Nano),
		}
	}

	if err := s.client.Insert(ctx, s.collectionName, vectors, payloads); err != nil {
		return fmt.Errorf("insert %d memories: %w", len(memories), err)
	}
	return nil
}

func (s *MilvusVectorStore) Search(ctx context.Context, vec []float32, topK int) ([]*entity.Memory, error) {
	results, err := s.client.Search(ctx, s.collectionName, vec, topK)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	memories := make([]*entity.Memory, len(results))
	for i, r := range results {
		memories[i] = &entity.Memory{
			ID:             getString(r.Payload, "memory_id"),
			FragmentID:     getString(r.Payload, "fragment_id"),
			CollectionName: s.collectionName,
			CreatedAt:      parseTime(r.Payload, "created_at"),
			// Embedding is not returned by search (too large to transfer).
		}
	}
	return memories, nil
}

// ---------- MemoryRepository ----------

func (s *MilvusVectorStore) Save(ctx context.Context, memories []*entity.Memory) error {
	return s.Upsert(ctx, memories)
}

// FindByDocumentID is not directly supported because entity.Memory holds
// FragmentID, not DocumentID. Cross-aggregate lookups (document → fragment →
// memory) are coordinated at the use-case layer. Returns an empty slice.
func (s *MilvusVectorStore) FindByDocumentID(_ context.Context, _ string) ([]*entity.Memory, error) {
	return nil, nil
}

// ---------- payload helpers ----------

func getString(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func parseTime(m map[string]any, key string) time.Time {
	s, ok := m[key].(string)
	if !ok {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
