package entity

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// Document represents a raw document uploaded by the user.
type Document struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewDocument creates a Document with a generated UUID and current timestamp.
func NewDocument(title, content, source string) (*Document, error) {
	if title == "" {
		return nil, errors.New("document: title is required")
	}
	if content == "" {
		return nil, errors.New("document: content is required")
	}
	now := time.Now()
	return &Document{
		ID:        newID(),
		Title:     title,
		Content:   content,
		Source:    source,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// newID generates a UUID v4 string using crypto/rand (no external dependency).
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	h := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}
