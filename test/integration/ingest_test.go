//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/api/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHealthCheck does not need Docker — uses lite env.
func TestHealthCheck(t *testing.T) {
	env := setupLiteEnv(t)

	rr := doRequest(t, env, http.MethodGet, "/health", nil, "")
	assert.Equal(t, http.StatusOK, rr.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "ok", body["status"])
}

// TestAuthRequired does not need Docker — uses lite env.
func TestAuthRequired(t *testing.T) {
	env := setupLiteEnv(t)

	rr := doRequest(t, env, http.MethodPost, "/v1/documents", dto.IngestRequest{
		Title:   "Test",
		Content: "Hello",
	}, "") // no API key

	assert.Equal(t, http.StatusUnauthorized, rr.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "unauthorized", body["error"])
}

// TestIngestAndQuery is the full end-to-end test.
// Requires Docker — uses setupFullEnv (skips if Docker unavailable).
func TestIngestAndQuery(t *testing.T) {
	env := setupFullEnv(t)

	// ── Step 1: Ingest a document ────────────────────────────────
	ingestReq := dto.IngestRequest{
		Title:   "EchoSoul Architecture",
		Content: "EchoSoul is a personal digital twin system built with Go and Clean Architecture. It uses Milvus for vector storage and DeepSeek for LLM inference. UNIQUE_TEST_KEYWORD_12345.",
		Source:  "integration-test",
	}

	rr := doRequest(t, env, http.MethodPost, "/v1/documents", ingestReq, testAPIKey)
	require.Equal(t, http.StatusCreated, rr.Code, "ingest response: %s", rr.Body.String())

	var ingestResp dto.IngestResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &ingestResp))

	assert.NotEmpty(t, ingestResp.DocumentID)
	assert.Greater(t, ingestResp.FragmentCount, 0)
	assert.Equal(t, testEmbDim, ingestResp.EmbeddingDim)

	t.Logf("ingested doc=%s fragments=%d dim=%d",
		ingestResp.DocumentID, ingestResp.FragmentCount, ingestResp.EmbeddingDim)

	// ── Step 2: Query the ingested knowledge ─────────────────────
	queryReq := dto.QueryRequest{
		Question: "What is EchoSoul?",
		TopK:     5,
	}

	rr = doRequest(t, env, http.MethodPost, "/v1/query", queryReq, testAPIKey)
	require.Equal(t, http.StatusOK, rr.Code, "query response: %s", rr.Body.String())

	var queryResp dto.QueryResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &queryResp))

	assert.Contains(t, queryResp.Answer, "INTEGRATION_TEST_MARKER")
	assert.NotEmpty(t, queryResp.Sources)
	assert.GreaterOrEqual(t, queryResp.LatencyMs, int64(0))

	t.Logf("query answer=%q sources=%v latency=%dms",
		queryResp.Answer, queryResp.Sources, queryResp.LatencyMs)
}

// TestIngestWithLiteEnv tests the ingest pipeline using the mock vector store.
func TestIngestWithLiteEnv(t *testing.T) {
	env := setupLiteEnv(t)

	rr := doRequest(t, env, http.MethodPost, "/v1/documents", dto.IngestRequest{
		Title:   "Lite Test",
		Content: "Some content for the lite environment test.",
		Source:  "lite",
	}, testAPIKey)

	assert.Equal(t, http.StatusCreated, rr.Code, "body: %s", rr.Body.String())

	var resp dto.IngestResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.DocumentID)
	assert.Greater(t, resp.FragmentCount, 0)
}
