package llm

import "context"

// Message represents a single chat message in the OpenAI conversation format.
type Message struct {
	Role    string `json:"role"`    // "system", "user", or "assistant"
	Content string `json:"content"`
}

// LLMClient sends a conversation to a large language model and returns the
// assistant's reply as a plain string.
type LLMClient interface {
	Complete(ctx context.Context, messages []Message) (string, error)
}
