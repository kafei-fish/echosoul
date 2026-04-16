package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// compile-time interface checks
var (
	_ Embedder      = (*OpenAICompatEmbedder)(nil)
	_ BatchEmbedder = (*OpenAICompatEmbedder)(nil)
)

// OpenAICompatEmbedder calls any OpenAI-compatible /v1/embeddings endpoint
// (DeepSeek, OpenAI, etc.) by switching base URL and API key.
type OpenAICompatEmbedder struct {
	baseURL string
	apiKey  string
	model   string
	http    *http.Client
}

// NewOpenAICompatEmbedder creates an embedder. baseURL should NOT include a
// trailing slash or the /embeddings path (e.g. "https://api.deepseek.com/v1").
func NewOpenAICompatEmbedder(baseURL, apiKey, model string) *OpenAICompatEmbedder {
	return &OpenAICompatEmbedder{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		http:    &http.Client{},
	}
}

// ---------- OpenAI /v1/embeddings request / response ----------

type embeddingRequest struct {
	Model string `json:"model"`
	Input any    `json:"input"` // string or []string
}

type embeddingResponse struct {
	Data  []embeddingData `json:"data"`
	Error *apiError       `json:"error,omitempty"`
}

type embeddingData struct {
	Index     int       `json:"index"`
	Embedding []float32 `json:"embedding"`
}

type apiError struct {
	Message string `json:"message"`
}

// ---------- Embed (single) ----------

func (e *OpenAICompatEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	vecs, err := e.call(ctx, text)
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 {
		return nil, fmt.Errorf("embeddings api returned no data")
	}
	return vecs[0], nil
}

// ---------- EmbedBatch ----------

func (e *OpenAICompatEmbedder) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	return e.call(ctx, texts)
}

// ---------- shared call ----------

func (e *OpenAICompatEmbedder) call(ctx context.Context, input any) ([][]float32, error) {
	body, err := json.Marshal(embeddingRequest{
		Model: e.model,
		Input: input,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := e.baseURL + "/embeddings"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.apiKey)

	resp, err := e.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http do: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embeddings api %d: %s", resp.StatusCode, respBody)
	}

	var embResp embeddingResponse
	if err := json.Unmarshal(respBody, &embResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	if embResp.Error != nil {
		return nil, fmt.Errorf("embeddings api error: %s", embResp.Error.Message)
	}

	if len(embResp.Data) == 0 {
		return nil, nil
	}

	// OpenAI returns data sorted by index; sort to be safe.
	vecs := make([][]float32, len(embResp.Data))
	for _, d := range embResp.Data {
		if d.Index < 0 || d.Index >= len(vecs) {
			return nil, fmt.Errorf("invalid index %d in embeddings response", d.Index)
		}
		vecs[d.Index] = d.Embedding
	}
	return vecs, nil
}
