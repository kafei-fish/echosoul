package embed_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/rag/embed"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- helpers ----------

type embReq struct {
	Model string `json:"model"`
	Input any    `json:"input"`
}

func mockServer(t *testing.T, statusCode int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// ---------- Embed (single) ----------

func TestEmbed_OK(t *testing.T) {
	resp := `{
		"data": [{"index": 0, "embedding": [0.1, 0.2, 0.3]}]
	}`
	srv := mockServer(t, http.StatusOK, resp)

	e := embed.NewOpenAICompatEmbedder(srv.URL, "sk-test", "text-embedding-v3")
	vec, err := e.Embed(context.Background(), "hello")
	require.NoError(t, err)

	require.Len(t, vec, 3)
	assert.InDelta(t, 0.1, float64(vec[0]), 1e-6)
	assert.InDelta(t, 0.2, float64(vec[1]), 1e-6)
	assert.InDelta(t, 0.3, float64(vec[2]), 1e-6)
}

func TestEmbed_SendsCorrectRequest(t *testing.T) {
	var gotAuth string
	var gotPath string
	var gotBody embReq

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[0.5]}]}`))
	}))
	t.Cleanup(srv.Close)

	e := embed.NewOpenAICompatEmbedder(srv.URL, "sk-secret", "text-embedding-v3")
	_, err := e.Embed(context.Background(), "test input")
	require.NoError(t, err)

	assert.Equal(t, "/embeddings", gotPath)
	assert.Equal(t, "Bearer sk-secret", gotAuth)
	assert.Equal(t, "text-embedding-v3", gotBody.Model)
	assert.Equal(t, "test input", gotBody.Input)
}

func TestEmbed_EmptyData(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `{"data":[]}`)
	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")

	_, err := e.Embed(context.Background(), "x")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no data")
}

// ---------- EmbedBatch ----------

func TestEmbedBatch_OK(t *testing.T) {
	resp := `{
		"data": [
			{"index": 0, "embedding": [0.1, 0.2]},
			{"index": 1, "embedding": [0.3, 0.4]}
		]
	}`
	srv := mockServer(t, http.StatusOK, resp)

	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")
	vecs, err := e.EmbedBatch(context.Background(), []string{"hello", "world"})
	require.NoError(t, err)

	require.Len(t, vecs, 2)
	assert.InDelta(t, 0.1, float64(vecs[0][0]), 1e-6)
	assert.InDelta(t, 0.3, float64(vecs[1][0]), 1e-6)
}

func TestEmbedBatch_SendsBatchInput(t *testing.T) {
	var gotBody json.RawMessage

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[2]}]}`))
	}))
	t.Cleanup(srv.Close)

	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")
	_, err := e.EmbedBatch(context.Background(), []string{"a", "b"})
	require.NoError(t, err)

	// The input field should be a JSON array ["a","b"], not a string.
	var parsed struct {
		Input []string `json:"input"`
	}
	require.NoError(t, json.Unmarshal(gotBody, &parsed))
	assert.Equal(t, []string{"a", "b"}, parsed.Input)
}

func TestEmbedBatch_ReordersOutOfOrderIndices(t *testing.T) {
	// API might return data entries out of order.
	resp := `{
		"data": [
			{"index": 1, "embedding": [0.9, 0.8]},
			{"index": 0, "embedding": [0.1, 0.2]}
		]
	}`
	srv := mockServer(t, http.StatusOK, resp)

	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")
	vecs, err := e.EmbedBatch(context.Background(), []string{"first", "second"})
	require.NoError(t, err)

	require.Len(t, vecs, 2)
	assert.InDelta(t, 0.1, float64(vecs[0][0]), 1e-6) // index 0
	assert.InDelta(t, 0.9, float64(vecs[1][0]), 1e-6) // index 1
}

func TestEmbedBatch_Empty(t *testing.T) {
	e := embed.NewOpenAICompatEmbedder("http://unused", "k", "m")
	vecs, err := e.EmbedBatch(context.Background(), nil)
	require.NoError(t, err)
	assert.Nil(t, vecs)
}

// ---------- error paths ----------

func TestEmbed_NonOKStatus(t *testing.T) {
	srv := mockServer(t, http.StatusUnauthorized, `{"error":{"message":"invalid key"}}`)
	e := embed.NewOpenAICompatEmbedder(srv.URL, "bad", "m")

	_, err := e.Embed(context.Background(), "x")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "401")
}

func TestEmbed_APIErrorInBody(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `{"error":{"message":"model not found"},"data":[]}`)
	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")

	_, err := e.Embed(context.Background(), "x")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "model not found")
}

func TestEmbed_InvalidJSON(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `{broken`)
	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")

	_, err := e.Embed(context.Background(), "x")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestEmbed_InvalidIndex(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `{"data":[{"index":5,"embedding":[1]}]}`)
	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")

	_, err := e.Embed(context.Background(), "x")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid index")
}

func TestEmbed_ContextCancelled(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `{"data":[{"index":0,"embedding":[1]}]}`)
	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := e.Embed(ctx, "x")
	assert.Error(t, err)
}

func TestEmbed_TrailingSlash(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1]}]}`))
	}))
	t.Cleanup(srv.Close)

	e := embed.NewOpenAICompatEmbedder(srv.URL+"/", "k", "m")
	_, err := e.Embed(context.Background(), "x")
	require.NoError(t, err)
	assert.Equal(t, "/embeddings", gotPath)
}

// ---------- float32 precision ----------

func TestEmbed_Float32Precision(t *testing.T) {
	// Verify small float32 values survive JSON roundtrip.
	resp := `{"data":[{"index":0,"embedding":[1.0e-7, -0.123456789, 99999.5]}]}`
	srv := mockServer(t, http.StatusOK, resp)

	e := embed.NewOpenAICompatEmbedder(srv.URL, "k", "m")
	vec, err := e.Embed(context.Background(), "x")
	require.NoError(t, err)

	assert.InDelta(t, 1e-7, float64(vec[0]), 1e-10)
	assert.InDelta(t, -0.123456789, float64(vec[1]), 1e-6)
	assert.InDelta(t, 99999.5, float64(vec[2]), 0.1)
}
