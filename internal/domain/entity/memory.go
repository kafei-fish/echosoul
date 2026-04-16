package entity

import (
	"errors"
	"time"
)

// Memory represents a vectorised fragment stored in the vector database.
type Memory struct {
	ID             string    `json:"id"`
	FragmentID     string    `json:"fragment_id"`
	Embedding      []float32 `json:"embedding"`
	CollectionName string    `json:"collection_name"`
	CreatedAt      time.Time `json:"created_at"`
}

// NewMemory creates a Memory with a generated UUID and current timestamp.
func NewMemory(fragmentID string, embedding []float32, collectionName string) (*Memory, error) {
	if fragmentID == "" {
		return nil, errors.New("memory: fragment_id is required")
	}
	if len(embedding) == 0 {
		return nil, errors.New("memory: embedding must not be empty")
	}
	if collectionName == "" {
		return nil, errors.New("memory: collection_name is required")
	}
	return &Memory{
		ID:             newID(),
		FragmentID:     fragmentID,
		Embedding:      embedding,
		CollectionName: collectionName,
		CreatedAt:      time.Now(),
	}, nil
}
