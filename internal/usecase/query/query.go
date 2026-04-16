package query

import (
	"context"
	"fmt"
	"time"

	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	"github.com/LiXiaolong/echosoul/internal/infra/llm"
	"github.com/LiXiaolong/echosoul/internal/rag/retrieval"
)

const emptyRecallAnswer = "抱歉，我的记忆中没有找到与此相关的内容。"

// QueryRequest holds the input for the query use case.
type QueryRequest struct {
	Question  string
	TopK      int // default 5 if zero
	MaxTokens int // reserved for future use
}

// QueryResult holds the output of a successful query.
type QueryResult struct {
	Answer    string
	Sources   []string // recalled Fragment IDs
	LatencyMs int64
}

// QueryUseCase orchestrates the RAG query pipeline:
// Retrieve → PromptBuilder → LLMClient.Complete.
type QueryUseCase struct {
	retriever *retrieval.Retriever
	prompt    *retrieval.PromptBuilder
	llm       llm.LLMClient
}

func NewQueryUseCase(
	retriever *retrieval.Retriever,
	prompt *retrieval.PromptBuilder,
	llmClient llm.LLMClient,
) *QueryUseCase {
	return &QueryUseCase{
		retriever: retriever,
		prompt:    prompt,
		llm:       llmClient,
	}
}

func (u *QueryUseCase) Execute(ctx context.Context, req QueryRequest) (*QueryResult, error) {
	start := time.Now()

	topK := req.TopK
	if topK <= 0 {
		topK = 5
	}

	// Step 2: Retrieve relevant fragments.
	frags, err := u.retriever.Retrieve(ctx, req.Question, topK)
	if err != nil {
		return nil, fmt.Errorf("retrieve: %w", err)
	}

	// Step 3: Empty recall → return canned answer, skip LLM.
	if len(frags) == 0 {
		return &QueryResult{
			Answer:    emptyRecallAnswer,
			Sources:   nil,
			LatencyMs: time.Since(start).Milliseconds(),
		}, nil
	}

	// Step 4: Build prompt from fragments + question.
	promptText := u.prompt.Build(req.Question, frags)

	// Step 5: Call LLM.
	answer, err := u.llm.Complete(ctx, []llm.Message{
		{Role: "user", Content: promptText},
	})
	if err != nil {
		return nil, fmt.Errorf("llm complete: %w", err)
	}

	// Step 6: Assemble result.
	sources := extractIDs(frags)

	return &QueryResult{
		Answer:    answer,
		Sources:   sources,
		LatencyMs: time.Since(start).Milliseconds(),
	}, nil
}

func extractIDs(frags []*entity.Fragment) []string {
	ids := make([]string, len(frags))
	for i, f := range frags {
		ids[i] = f.ID
	}
	return ids
}
