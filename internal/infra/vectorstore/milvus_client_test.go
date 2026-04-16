package vectorstore

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- mock ----------

type mockMilvusAPI struct {
	collections map[string]int              // name → dim
	rows        map[string][]mockRow        // name → rows
	returnErr   error                       // injected error for any call
	searchHits  []rawHit                    // canned search response
}

type mockRow struct {
	ID      string
	Vector  []float32
	Payload []byte
}

func newMock() *mockMilvusAPI {
	return &mockMilvusAPI{
		collections: make(map[string]int),
		rows:        make(map[string][]mockRow),
	}
}

func (m *mockMilvusAPI) hasCollection(_ context.Context, name string) (bool, error) {
	if m.returnErr != nil {
		return false, m.returnErr
	}
	_, ok := m.collections[name]
	return ok, nil
}

func (m *mockMilvusAPI) createCollection(_ context.Context, name string, dim int) error {
	if m.returnErr != nil {
		return m.returnErr
	}
	m.collections[name] = dim
	return nil
}

func (m *mockMilvusAPI) insert(_ context.Context, name string, ids []string, vectors [][]float32, payloads [][]byte) error {
	if m.returnErr != nil {
		return m.returnErr
	}
	for i := range ids {
		m.rows[name] = append(m.rows[name], mockRow{
			ID:      ids[i],
			Vector:  vectors[i],
			Payload: payloads[i],
		})
	}
	return nil
}

func (m *mockMilvusAPI) search(_ context.Context, _ string, _ []float32, _ int) ([]rawHit, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	return m.searchHits, nil
}

// ---------- EnsureCollection ----------

func TestEnsureCollection_CreatesWhenMissing(t *testing.T) {
	mock := newMock()
	c := newTestClient(mock)

	err := c.EnsureCollection(context.Background(), "test_col", 1024)
	require.NoError(t, err)
	assert.Equal(t, 1024, mock.collections["test_col"])
}

func TestEnsureCollection_SkipsWhenExists(t *testing.T) {
	mock := newMock()
	mock.collections["test_col"] = 512
	c := newTestClient(mock)

	err := c.EnsureCollection(context.Background(), "test_col", 1024)
	require.NoError(t, err)
	// dim should stay 512, not overwritten to 1024
	assert.Equal(t, 512, mock.collections["test_col"])
}

func TestEnsureCollection_PropagatesError(t *testing.T) {
	mock := newMock()
	mock.returnErr = errors.New("connection refused")
	c := newTestClient(mock)

	err := c.EnsureCollection(context.Background(), "x", 128)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "connection refused")
}

// ---------- Insert ----------

func TestInsert_OK(t *testing.T) {
	mock := newMock()
	c := newTestClient(mock)

	vectors := [][]float32{{0.1, 0.2}, {0.3, 0.4}}
	payloads := []map[string]any{
		{"fragment_id": "f1", "text": "hello"},
		{"fragment_id": "f2", "text": "world"},
	}

	err := c.Insert(context.Background(), "col", vectors, payloads)
	require.NoError(t, err)
	require.Len(t, mock.rows["col"], 2)

	// Verify payload was JSON-marshalled correctly.
	var p map[string]any
	require.NoError(t, json.Unmarshal(mock.rows["col"][0].Payload, &p))
	assert.Equal(t, "f1", p["fragment_id"])

	// Verify vectors passed through.
	assert.InDelta(t, 0.1, mock.rows["col"][0].Vector[0], 1e-6)

	// Verify IDs were generated (non-empty, distinct).
	assert.NotEmpty(t, mock.rows["col"][0].ID)
	assert.NotEqual(t, mock.rows["col"][0].ID, mock.rows["col"][1].ID)
}

func TestInsert_LengthMismatch(t *testing.T) {
	c := newTestClient(newMock())
	err := c.Insert(context.Background(), "col", [][]float32{{1}}, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "mismatch")
}

func TestInsert_Empty(t *testing.T) {
	c := newTestClient(newMock())
	err := c.Insert(context.Background(), "col", nil, nil)
	assert.NoError(t, err)
}

func TestInsert_PropagatesError(t *testing.T) {
	mock := newMock()
	mock.returnErr = errors.New("disk full")
	c := newTestClient(mock)

	err := c.Insert(context.Background(), "col",
		[][]float32{{1}},
		[]map[string]any{{"k": "v"}},
	)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "disk full")
}

// ---------- Search ----------

func TestSearch_OK(t *testing.T) {
	mock := newMock()
	mock.searchHits = []rawHit{
		{ID: "id-1", Score: 0.95, Payload: []byte(`{"fragment_id":"f1","text":"hello"}`)},
		{ID: "id-2", Score: 0.80, Payload: []byte(`{"fragment_id":"f2"}`)},
	}
	c := newTestClient(mock)

	results, err := c.Search(context.Background(), "col", []float32{0.1, 0.2}, 5)
	require.NoError(t, err)
	require.Len(t, results, 2)

	assert.Equal(t, "id-1", results[0].ID)
	assert.InDelta(t, 0.95, float64(results[0].Score), 1e-6)
	assert.Equal(t, "f1", results[0].Payload["fragment_id"])
	assert.Equal(t, "hello", results[0].Payload["text"])

	assert.Equal(t, "id-2", results[1].ID)
	assert.InDelta(t, 0.80, float64(results[1].Score), 1e-6)
}

func TestSearch_EmptyResults(t *testing.T) {
	mock := newMock()
	mock.searchHits = nil
	c := newTestClient(mock)

	results, err := c.Search(context.Background(), "col", []float32{0.1}, 3)
	require.NoError(t, err)
	assert.Empty(t, results)
}

func TestSearch_NilPayload(t *testing.T) {
	mock := newMock()
	mock.searchHits = []rawHit{
		{ID: "id-1", Score: 0.5, Payload: nil},
	}
	c := newTestClient(mock)

	results, err := c.Search(context.Background(), "col", []float32{0.1}, 1)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Nil(t, results[0].Payload)
}

func TestSearch_InvalidPayloadJSON(t *testing.T) {
	mock := newMock()
	mock.searchHits = []rawHit{
		{ID: "id-1", Score: 0.5, Payload: []byte(`{not json}`)},
	}
	c := newTestClient(mock)

	_, err := c.Search(context.Background(), "col", []float32{0.1}, 1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal payload")
}

func TestSearch_PropagatesError(t *testing.T) {
	mock := newMock()
	mock.returnErr = errors.New("timeout")
	c := newTestClient(mock)

	_, err := c.Search(context.Background(), "col", []float32{0.1}, 1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timeout")
}

// ---------- generateID ----------

func TestGenerateID_Format(t *testing.T) {
	id := generateID()
	assert.Len(t, id, 36) // 8-4-4-4-12
	// UUID v4: 13th char is '4', 18th char in [89ab]
	assert.Equal(t, byte('4'), id[14])
	assert.True(t, id[19] == '8' || id[19] == '9' || id[19] == 'a' || id[19] == 'b')
}

func TestGenerateID_Unique(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for i := 0; i < 1000; i++ {
		id := generateID()
		assert.False(t, seen[id], "duplicate id: %s", id)
		seen[id] = true
	}
}

// ---------- roundtrip: Insert payload marshaling → Search payload unmarshaling ----------

func TestInsertSearch_PayloadRoundtrip(t *testing.T) {
	mock := newMock()
	c := newTestClient(mock)

	original := map[string]any{
		"fragment_id": "frag-abc",
		"score":       float64(42),
		"nested":      map[string]any{"k": "v"},
	}

	require.NoError(t, c.Insert(context.Background(), "col",
		[][]float32{{0.1}},
		[]map[string]any{original},
	))

	// Feed the stored raw payload back as a search hit.
	mock.searchHits = []rawHit{{
		ID:      mock.rows["col"][0].ID,
		Score:   0.99,
		Payload: mock.rows["col"][0].Payload,
	}}

	results, err := c.Search(context.Background(), "col", []float32{0.1}, 1)
	require.NoError(t, err)
	require.Len(t, results, 1)

	assert.Equal(t, "frag-abc", results[0].Payload["fragment_id"])
	assert.InDelta(t, 42, results[0].Payload["score"].(float64), math.SmallestNonzeroFloat64)
}
