package vectorstore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// SearchResult holds one vector search hit.
type SearchResult struct {
	ID      string         `json:"id"`
	Score   float32        `json:"score"`
	Payload map[string]any `json:"payload"`
}

// MilvusClient wraps the Milvus Go SDK with a simpler three-method API.
// It delegates all Milvus SDK calls to the internal milvusAPI interface,
// which is backed by sdkAdapter in production and a mock in tests.
type MilvusClient struct {
	api milvusAPI
}

// ---------- internal abstraction (uses only stdlib types → trivially mockable) ----------

type milvusAPI interface {
	hasCollection(ctx context.Context, name string) (bool, error)
	createCollection(ctx context.Context, name string, dim int) error
	insert(ctx context.Context, name string, ids []string, vectors [][]float32, payloads [][]byte) error
	search(ctx context.Context, name string, vec []float32, topK int) ([]rawHit, error)
}

type rawHit struct {
	ID      string
	Score   float32
	Payload []byte // JSON
}

// ---------- constructors ----------

// NewMilvusClient connects to a real Milvus instance at addr (e.g. "localhost:19530").
func NewMilvusClient(ctx context.Context, addr string) (*MilvusClient, error) {
	adapter, err := newSDKAdapter(ctx, addr)
	if err != nil {
		return nil, err
	}
	return &MilvusClient{api: adapter}, nil
}

// newTestClient creates a MilvusClient backed by the given mock (test only).
func newTestClient(api milvusAPI) *MilvusClient {
	return &MilvusClient{api: api}
}

// ---------- public methods ----------

// EnsureCollection creates the collection + index if it doesn't already exist.
// Schema: id VarChar(128) PK, vector FloatVector(dim), payload JSON.
func (m *MilvusClient) EnsureCollection(ctx context.Context, name string, dim int) error {
	exists, err := m.api.hasCollection(ctx, name)
	if err != nil {
		return fmt.Errorf("check collection %q: %w", name, err)
	}
	if exists {
		return nil
	}
	if err := m.api.createCollection(ctx, name, dim); err != nil {
		return fmt.Errorf("create collection %q: %w", name, err)
	}
	return nil
}

// Insert stores vectors with their JSON payloads. Primary-key IDs are
// auto-generated (UUID v4). Returns nil on empty input.
func (m *MilvusClient) Insert(ctx context.Context, name string, vectors [][]float32, payloads []map[string]any) error {
	if len(vectors) != len(payloads) {
		return fmt.Errorf("vectors (%d) and payloads (%d) length mismatch", len(vectors), len(payloads))
	}
	if len(vectors) == 0 {
		return nil
	}

	ids := make([]string, len(vectors))
	raw := make([][]byte, len(payloads))
	for i, p := range payloads {
		ids[i] = generateID()
		b, err := json.Marshal(p)
		if err != nil {
			return fmt.Errorf("marshal payload[%d]: %w", i, err)
		}
		raw[i] = b
	}

	if err := m.api.insert(ctx, name, ids, vectors, raw); err != nil {
		return fmt.Errorf("insert %d vectors: %w", len(vectors), err)
	}
	return nil
}

// Search returns the top-K nearest neighbours, converting raw JSON payloads
// back to map[string]any.
func (m *MilvusClient) Search(ctx context.Context, name string, vec []float32, topK int) ([]SearchResult, error) {
	hits, err := m.api.search(ctx, name, vec, topK)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	results := make([]SearchResult, len(hits))
	for i, h := range hits {
		var payload map[string]any
		if len(h.Payload) > 0 {
			if err := json.Unmarshal(h.Payload, &payload); err != nil {
				return nil, fmt.Errorf("unmarshal payload[%d]: %w", i, err)
			}
		}
		results[i] = SearchResult{
			ID:      h.ID,
			Score:   h.Score,
			Payload: payload,
		}
	}
	return results, nil
}

// ---------- helpers ----------

func generateID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	h := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}
