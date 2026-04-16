package dto

const (
	DefaultTopK      = 5
	DefaultMaxTokens = 1024
)

// QueryRequest is the JSON body for POST /v1/query.
type QueryRequest struct {
	Question  string `json:"question"`
	TopK      int    `json:"top_k,omitempty"`
	MaxTokens int    `json:"max_tokens,omitempty"`
}

// ApplyDefaults fills zero-valued fields with sensible defaults.
func (r *QueryRequest) ApplyDefaults() {
	if r.TopK <= 0 {
		r.TopK = DefaultTopK
	}
	if r.MaxTokens <= 0 {
		r.MaxTokens = DefaultMaxTokens
	}
}

// QueryResponse is returned on successful query.
type QueryResponse struct {
	Answer    string   `json:"answer"`
	Sources   []string `json:"sources"`
	LatencyMs int64    `json:"latency_ms"`
}

// ErrorResponse is a uniform JSON error body.
type ErrorResponse struct {
	Error string `json:"error"`
}
