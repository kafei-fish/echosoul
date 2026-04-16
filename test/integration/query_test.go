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

// TestQueryWithoutIngest_EmptyRecall uses the full Docker env.
// Skips if Docker is not available.
func TestQueryWithoutIngest_EmptyRecall(t *testing.T) {
	env := setupFullEnv(t)

	rr := doRequest(t, env, http.MethodPost, "/v1/query", dto.QueryRequest{
		Question: "Something that does not exist",
		TopK:     3,
	}, testAPIKey)
	require.Equal(t, http.StatusOK, rr.Code)

	var resp dto.QueryResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))

	assert.Contains(t, resp.Answer, "抱歉")
	assert.Empty(t, resp.Sources)
}

// TestQueryMissingQuestion_400 does not need Docker — uses lite env.
func TestQueryMissingQuestion_400(t *testing.T) {
	env := setupLiteEnv(t)

	rr := doRequest(t, env, http.MethodPost, "/v1/query", dto.QueryRequest{}, testAPIKey)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

// TestQueryWithLiteEnv tests ingest → query flow without Docker.
func TestQueryWithLiteEnv(t *testing.T) {
	env := setupLiteEnv(t)

	// Ingest first.
	doRequest(t, env, http.MethodPost, "/v1/documents", dto.IngestRequest{
		Title:   "Test",
		Content: "Go is a compiled language.",
	}, testAPIKey)

	// Query should get an answer (mock LLM always responds).
	rr := doRequest(t, env, http.MethodPost, "/v1/query", dto.QueryRequest{
		Question: "What is Go?",
		TopK:     3,
	}, testAPIKey)
	require.Equal(t, http.StatusOK, rr.Code)

	var resp dto.QueryResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Contains(t, resp.Answer, "INTEGRATION_TEST_MARKER")
	assert.NotEmpty(t, resp.Sources)
}
