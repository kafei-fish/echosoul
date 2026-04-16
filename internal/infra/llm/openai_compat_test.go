package llm_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/infra/llm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------- helpers ----------

// chatReq mirrors the OpenAI request body for assertion purposes.
type chatReq struct {
	Model    string        `json:"model"`
	Messages []llm.Message `json:"messages"`
}

func mockServer(t *testing.T, statusCode int, responseBody string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(responseBody))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// ---------- tests ----------

func TestComplete_OK(t *testing.T) {
	resp := `{
		"choices": [{
			"message": {"role": "assistant", "content": "Hello from mock LLM"}
		}]
	}`
	srv := mockServer(t, http.StatusOK, resp)

	client := llm.NewOpenAICompatClient(srv.URL, "sk-test", "deepseek-chat")
	answer, err := client.Complete(context.Background(), []llm.Message{
		{Role: "user", Content: "hi"},
	})
	require.NoError(t, err)
	assert.Equal(t, "Hello from mock LLM", answer)
}

func TestComplete_SendsCorrectRequest(t *testing.T) {
	var gotReq chatReq
	var gotAuth string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path

		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotReq)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	t.Cleanup(srv.Close)

	client := llm.NewOpenAICompatClient(srv.URL, "sk-secret-123", "deepseek-chat")
	_, err := client.Complete(context.Background(), []llm.Message{
		{Role: "system", Content: "You are helpful."},
		{Role: "user", Content: "What is Go?"},
	})
	require.NoError(t, err)

	assert.Equal(t, "/chat/completions", gotPath)
	assert.Equal(t, "Bearer sk-secret-123", gotAuth)
	assert.Equal(t, "deepseek-chat", gotReq.Model)
	require.Len(t, gotReq.Messages, 2)
	assert.Equal(t, "system", gotReq.Messages[0].Role)
	assert.Equal(t, "user", gotReq.Messages[1].Role)
}

func TestComplete_APIError_NonOKStatus(t *testing.T) {
	srv := mockServer(t, http.StatusTooManyRequests, `{"error":{"message":"rate limited"}}`)

	client := llm.NewOpenAICompatClient(srv.URL, "sk-test", "m")
	_, err := client.Complete(context.Background(), []llm.Message{{Role: "user", Content: "hi"}})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "429")
}

func TestComplete_APIError_InBody(t *testing.T) {
	resp := `{"error":{"message":"invalid api key"},"choices":[]}`
	srv := mockServer(t, http.StatusOK, resp)

	client := llm.NewOpenAICompatClient(srv.URL, "bad-key", "m")
	_, err := client.Complete(context.Background(), []llm.Message{{Role: "user", Content: "hi"}})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid api key")
}

func TestComplete_EmptyChoices(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `{"choices":[]}`)

	client := llm.NewOpenAICompatClient(srv.URL, "sk-test", "m")
	_, err := client.Complete(context.Background(), []llm.Message{{Role: "user", Content: "hi"}})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no choices")
}

func TestComplete_InvalidJSON(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `not json at all`)

	client := llm.NewOpenAICompatClient(srv.URL, "sk-test", "m")
	_, err := client.Complete(context.Background(), []llm.Message{{Role: "user", Content: "hi"}})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestComplete_ContextCancelled(t *testing.T) {
	srv := mockServer(t, http.StatusOK, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)

	client := llm.NewOpenAICompatClient(srv.URL, "sk-test", "m")
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := client.Complete(ctx, []llm.Message{{Role: "user", Content: "hi"}})
	assert.Error(t, err)
}

func TestComplete_TrailingSlashInBaseURL(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	t.Cleanup(srv.Close)

	// Trailing slash should not cause double-slash in URL.
	client := llm.NewOpenAICompatClient(srv.URL+"/", "sk-test", "m")
	_, err := client.Complete(context.Background(), []llm.Message{{Role: "user", Content: "hi"}})
	require.NoError(t, err)
	assert.Equal(t, "/chat/completions", gotPath)
}
