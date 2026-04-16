package transform

import (
	"fmt"
	"strings"

	tiktoken "github.com/pkoukk/tiktoken-go"
)

// Chunker splits text into token-bounded chunks with overlap.
// It encodes text into token IDs, applies a sliding window, and decodes
// each window back to a string — this guarantees safe slicing across
// multi-byte characters (CJK, emoji, etc.).
type Chunker struct {
	maxTokens int
	overlap   int
	enc       *tiktoken.Tiktoken
}

// NewChunker creates a Chunker using the cl100k_base encoding.
// maxTokens is the maximum tokens per chunk; overlap is the number of
// tokens shared between adjacent chunks.
func NewChunker(maxTokens, overlap int) (*Chunker, error) {
	enc, err := tiktoken.GetEncoding("cl100k_base")
	if err != nil {
		return nil, fmt.Errorf("get cl100k_base encoding: %w", err)
	}
	return &Chunker{
		maxTokens: maxTokens,
		overlap:   overlap,
		enc:       enc,
	}, nil
}

// Chunk splits text into chunks of at most maxTokens tokens, with overlap
// tokens shared between consecutive chunks.
//
// Algorithm:
//  1. Encode entire text → []int token IDs
//  2. Sliding window: start at 0, step = maxTokens − overlap
//  3. For each window [start : start+maxTokens], Decode back to string
//  4. Stop when the window reaches the end of the token array
func (c *Chunker) Chunk(text string) []string {
	if text == "" {
		return nil
	}

	tokens := c.enc.EncodeOrdinary(text)
	total := len(tokens)

	if total <= c.maxTokens {
		return []string{text}
	}

	step := c.maxTokens - c.overlap
	if step <= 0 {
		step = 1
	}

	var chunks []string
	for start := 0; start < total; start += step {
		end := start + c.maxTokens
		if end > total {
			end = total
		}
		// Decode token IDs back to text, then strip any invalid UTF-8
		// bytes that appear when a multi-byte character's byte-tokens
		// are split at the chunk boundary. The overlap guarantees the
		// complete character appears in an adjacent chunk.
		chunk := strings.ToValidUTF8(c.enc.Decode(tokens[start:end]), "")
		chunks = append(chunks, chunk)
		if end == total {
			break
		}
	}
	return chunks
}

// CountTokens returns the number of cl100k_base tokens in the text.
func (c *Chunker) CountTokens(text string) int {
	return len(c.enc.EncodeOrdinary(text))
}
