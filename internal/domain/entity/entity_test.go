package entity_test

import (
	"regexp"
	"testing"
	"time"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// ---------- Document ----------

func TestNewDocument_OK(t *testing.T) {
	before := time.Now()
	doc, err := entity.NewDocument("My Note", "hello world", "obsidian")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !uuidRe.MatchString(doc.ID) {
		t.Errorf("ID %q is not a valid UUID v4", doc.ID)
	}
	if doc.Title != "My Note" {
		t.Errorf("Title = %q, want %q", doc.Title, "My Note")
	}
	if doc.Content != "hello world" {
		t.Errorf("Content = %q, want %q", doc.Content, "hello world")
	}
	if doc.Source != "obsidian" {
		t.Errorf("Source = %q, want %q", doc.Source, "obsidian")
	}
	if doc.CreatedAt.Before(before) {
		t.Error("CreatedAt should be >= test start time")
	}
	if doc.UpdatedAt != doc.CreatedAt {
		t.Error("UpdatedAt should equal CreatedAt on creation")
	}
}

func TestNewDocument_EmptyTitle(t *testing.T) {
	_, err := entity.NewDocument("", "content", "")
	if err == nil {
		t.Fatal("expected error for empty title")
	}
}

func TestNewDocument_EmptyContent(t *testing.T) {
	_, err := entity.NewDocument("title", "", "")
	if err == nil {
		t.Fatal("expected error for empty content")
	}
}

func TestNewDocument_SourceOptional(t *testing.T) {
	doc, err := entity.NewDocument("title", "content", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Source != "" {
		t.Errorf("Source = %q, want empty", doc.Source)
	}
}

// ---------- Fragment ----------

func TestNewFragment_OK(t *testing.T) {
	f, err := entity.NewFragment("doc-123", "chunk text", 100, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !uuidRe.MatchString(f.ID) {
		t.Errorf("ID %q is not a valid UUID v4", f.ID)
	}
	if f.DocumentID != "doc-123" {
		t.Errorf("DocumentID = %q, want %q", f.DocumentID, "doc-123")
	}
	if f.TokenCount != 100 {
		t.Errorf("TokenCount = %d, want 100", f.TokenCount)
	}
	if f.Index != 0 {
		t.Errorf("Index = %d, want 0", f.Index)
	}
}

func TestNewFragment_EmptyDocumentID(t *testing.T) {
	_, err := entity.NewFragment("", "text", 10, 0)
	if err == nil {
		t.Fatal("expected error for empty document_id")
	}
}

func TestNewFragment_EmptyContent(t *testing.T) {
	_, err := entity.NewFragment("doc-1", "", 10, 0)
	if err == nil {
		t.Fatal("expected error for empty content")
	}
}

func TestNewFragment_ZeroTokenCount(t *testing.T) {
	_, err := entity.NewFragment("doc-1", "text", 0, 0)
	if err == nil {
		t.Fatal("expected error for zero token_count")
	}
}

func TestNewFragment_NegativeIndex(t *testing.T) {
	_, err := entity.NewFragment("doc-1", "text", 10, -1)
	if err == nil {
		t.Fatal("expected error for negative index")
	}
}

// ---------- Memory ----------

func TestNewMemory_OK(t *testing.T) {
	vec := []float32{0.1, 0.2, 0.3}
	m, err := entity.NewMemory("frag-1", vec, "echosoul_memories")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !uuidRe.MatchString(m.ID) {
		t.Errorf("ID %q is not a valid UUID v4", m.ID)
	}
	if m.FragmentID != "frag-1" {
		t.Errorf("FragmentID = %q, want %q", m.FragmentID, "frag-1")
	}
	if len(m.Embedding) != 3 {
		t.Errorf("Embedding length = %d, want 3", len(m.Embedding))
	}
	if m.CollectionName != "echosoul_memories" {
		t.Errorf("CollectionName = %q, want %q", m.CollectionName, "echosoul_memories")
	}
}

func TestNewMemory_EmptyFragmentID(t *testing.T) {
	_, err := entity.NewMemory("", []float32{0.1}, "col")
	if err == nil {
		t.Fatal("expected error for empty fragment_id")
	}
}

func TestNewMemory_EmptyEmbedding(t *testing.T) {
	_, err := entity.NewMemory("frag-1", nil, "col")
	if err == nil {
		t.Fatal("expected error for nil embedding")
	}
	_, err = entity.NewMemory("frag-1", []float32{}, "col")
	if err == nil {
		t.Fatal("expected error for empty embedding")
	}
}

func TestNewMemory_EmptyCollectionName(t *testing.T) {
	_, err := entity.NewMemory("frag-1", []float32{0.1}, "")
	if err == nil {
		t.Fatal("expected error for empty collection_name")
	}
}

// ---------- ID uniqueness ----------

func TestNewID_Unique(t *testing.T) {
	d1, _ := entity.NewDocument("a", "b", "")
	d2, _ := entity.NewDocument("a", "b", "")
	if d1.ID == d2.ID {
		t.Errorf("two documents should not share the same ID: %s", d1.ID)
	}
}
