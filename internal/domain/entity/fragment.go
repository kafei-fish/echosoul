package entity

import (
	"errors"
	"time"
)

// Fragment represents a chunked piece of text derived from a Document.
type Fragment struct {
	ID         string    `json:"id"`
	DocumentID string    `json:"document_id"`
	Content    string    `json:"content"`
	TokenCount int       `json:"token_count"`
	Index      int       `json:"index"`
	CreatedAt  time.Time `json:"created_at"`
}

// NewFragment creates a Fragment with a generated UUID and current timestamp.
func NewFragment(documentID, content string, tokenCount, index int) (*Fragment, error) {
	if documentID == "" {
		return nil, errors.New("fragment: document_id is required")
	}
	if content == "" {
		return nil, errors.New("fragment: content is required")
	}
	if tokenCount <= 0 {
		return nil, errors.New("fragment: token_count must be positive")
	}
	if index < 0 {
		return nil, errors.New("fragment: index must be non-negative")
	}
	return &Fragment{
		ID:         newID(),
		DocumentID: documentID,
		Content:    content,
		TokenCount: tokenCount,
		Index:      index,
		CreatedAt:  time.Now(),
	}, nil
}
