package retrieval

import (
	"context"
	"fmt"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/domain/repository"
	"github.com/LiXiaolong/echosoul/internal/rag/embed"
	"github.com/LiXiaolong/echosoul/internal/rag/vector"
)

// Retriever embeds a question, searches the vector store for relevant memories,
// then resolves the underlying Fragment text through FragmentRepository.
type Retriever struct {
	embedder embed.Embedder
	store    vector.VectorStore
	fragRepo repository.FragmentRepository
}

func NewRetriever(
	embedder embed.Embedder,
	store vector.VectorStore,
	fragRepo repository.FragmentRepository,
) *Retriever {
	return &Retriever{
		embedder: embedder,
		store:    store,
		fragRepo: fragRepo,
	}
}

// Retrieve embeds the question, searches the vector store for the top-K
// closest memories, resolves each Memory.FragmentID to its Fragment, and
// returns the de-duplicated fragments in search-score order.
func (r *Retriever) Retrieve(ctx context.Context, question string, topK int) ([]*entity.Fragment, error) {
	vec, err := r.embedder.Embed(ctx, question)
	if err != nil {
		return nil, fmt.Errorf("embed question: %w", err)
	}

	memories, err := r.store.Search(ctx, vec, topK)
	if err != nil {
		return nil, fmt.Errorf("vector search: %w", err)
	}
	if len(memories) == 0 {
		return nil, nil
	}

	seen := make(map[string]bool, len(memories))
	var frags []*entity.Fragment
	for _, m := range memories {
		if seen[m.FragmentID] {
			continue
		}
		seen[m.FragmentID] = true

		f, err := r.fragRepo.FindByID(ctx, m.FragmentID)
		if err != nil {
			return nil, fmt.Errorf("find fragment %s: %w", m.FragmentID, err)
		}
		frags = append(frags, f)
	}
	return frags, nil
}
