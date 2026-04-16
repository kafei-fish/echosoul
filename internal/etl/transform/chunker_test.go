package transform_test

import (
	"strings"
	"testing"

	"github.com/LiXiaolong/echosoul/internal/etl/transform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newChunker is a test helper that fails the test on init error.
func newChunker(t *testing.T) *transform.Chunker {
	t.Helper()
	c, err := transform.NewChunker(512, 64)
	require.NoError(t, err)
	return c
}

// ---------- table-driven: edge cases ----------

func TestChunk_EdgeCases(t *testing.T) {
	ch := newChunker(t)

	tests := []struct {
		name       string
		input      string
		wantChunks int // exact expected count; -1 means "just check > 1"
	}{
		{"empty string", "", 0},
		{"single character", "a", 1},
		{"single word", "hello", 1},
		{"short sentence", "The quick brown fox jumps over the lazy dog.", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chunks := ch.Chunk(tt.input)
			if tt.wantChunks == 0 {
				assert.Nil(t, chunks)
			} else {
				assert.Len(t, chunks, tt.wantChunks)
			}
		})
	}
}

// ---------- exactly 512 tokens ----------

func TestChunk_Exact512Tokens(t *testing.T) {
	ch := newChunker(t)

	// Build text with exactly 512 tokens by iteratively adjusting.
	text := buildTextWithTokens(t, ch, 512)
	assert.Equal(t, 512, ch.CountTokens(text), "precondition: text must be exactly 512 tokens")

	chunks := ch.Chunk(text)
	require.Len(t, chunks, 1, "512 tokens should produce exactly 1 chunk")
	assert.Equal(t, text, chunks[0])
}

// ---------- 513 tokens → 2 chunks ----------

func TestChunk_513Tokens(t *testing.T) {
	ch := newChunker(t)

	text := buildTextWithTokens(t, ch, 513)
	assert.Equal(t, 513, ch.CountTokens(text))

	chunks := ch.Chunk(text)
	require.Len(t, chunks, 2)

	assert.Equal(t, 512, ch.CountTokens(chunks[0]))
	assert.LessOrEqual(t, ch.CountTokens(chunks[1]), 512)
	assert.Greater(t, ch.CountTokens(chunks[1]), 0)
}

// ---------- large text: verify invariants ----------

func TestChunk_LargeText_Invariants(t *testing.T) {
	ch := newChunker(t)

	text := buildTextWithTokens(t, ch, 2000)
	totalTokens := ch.CountTokens(text)
	assert.Equal(t, 2000, totalTokens)

	chunks := ch.Chunk(text)
	require.Greater(t, len(chunks), 1)

	for i, c := range chunks {
		tc := ch.CountTokens(c)
		assert.LessOrEqual(t, tc, 512, "chunk %d exceeds 512 tokens (%d)", i, tc)
		assert.Greater(t, tc, 0, "chunk %d is empty", i)
	}

	// First chunk should use the full window.
	assert.Equal(t, 512, ch.CountTokens(chunks[0]))
}

// ---------- overlap verification ----------

func TestChunk_OverlapBetweenAdjacentChunks(t *testing.T) {
	ch := newChunker(t)

	text := buildTextWithTokens(t, ch, 1024)
	chunks := ch.Chunk(text)
	require.Greater(t, len(chunks), 1)

	for i := 0; i < len(chunks)-1; i++ {
		// The tail of chunk[i] should appear at the start of chunk[i+1].
		// Because we slice on token IDs and decode, the overlap is exact.
		tailStart := len(chunks[i]) - overlapSuffix(chunks[i], chunks[i+1])
		assert.Less(t, tailStart, len(chunks[i]),
			"chunks %d and %d should overlap", i, i+1)
	}
}

// overlapSuffix returns the length of the longest suffix of a that is also
// a prefix of b.
func overlapSuffix(a, b string) int {
	maxLen := len(a)
	if len(b) < maxLen {
		maxLen = len(b)
	}
	for n := maxLen; n > 0; n-- {
		if a[len(a)-n:] == b[:n] {
			return n
		}
	}
	return 0
}

// ---------- CJK / emoji safety ----------

func TestChunk_CJK_NoCorruption(t *testing.T) {
	ch := newChunker(t)

	// ~3 tokens per CJK character in cl100k_base, build >512 tokens.
	text := strings.Repeat("你好世界测试文本中文分块验证安全性", 60)
	require.Greater(t, ch.CountTokens(text), 512)

	chunks := ch.Chunk(text)
	require.Greater(t, len(chunks), 1)

	for i, c := range chunks {
		// Every chunk must be valid UTF-8 (Go strings are always UTF-8,
		// but ensure no lone surrogates or garbage from bad slicing).
		for j, r := range c {
			assert.NotEqual(t, rune(0xFFFD), r,
				"chunk %d has replacement char at byte %d — bad slice", i, j)
		}
	}
}

func TestChunk_Emoji_NoCorruption(t *testing.T) {
	ch := newChunker(t)

	text := strings.Repeat("Hello 🎉🌍🚀 World 你好 ", 200)
	require.Greater(t, ch.CountTokens(text), 512)

	chunks := ch.Chunk(text)
	require.Greater(t, len(chunks), 1)

	// Reassembled text (without overlap) should not contain U+FFFD.
	joined := strings.Join(chunks, "")
	assert.NotContains(t, joined, "\uFFFD")
}

// ---------- CountTokens ----------

func TestCountTokens(t *testing.T) {
	ch := newChunker(t)

	assert.Equal(t, 0, ch.CountTokens(""))
	assert.Greater(t, ch.CountTokens("hello"), 0)

	// "hello world" is typically 2 tokens in cl100k_base.
	tc := ch.CountTokens("hello world")
	assert.GreaterOrEqual(t, tc, 2)
	assert.LessOrEqual(t, tc, 3)
}

// ---------- helper: build text with exact token count ----------

func buildTextWithTokens(t *testing.T, ch *transform.Chunker, target int) string {
	t.Helper()
	// "word " is consistently 1 token per word in cl100k_base for simple
	// ASCII words.  We generate numbered words to be safe.
	var b strings.Builder
	for i := 0; ; i++ {
		before := b.String()
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString("word")

		current := ch.CountTokens(b.String())
		if current == target {
			return b.String()
		}
		if current > target {
			// Overshot — return the string before the last append.
			// Then pad with single-char tokens.
			return padToTokens(t, ch, before, target)
		}
	}
}

func padToTokens(t *testing.T, ch *transform.Chunker, base string, target int) string {
	t.Helper()
	for ch.CountTokens(base) < target {
		base += " a"
	}
	// If we overshot by 1 because " a" added 2 tokens, trim and retry.
	for ch.CountTokens(base) > target && len(base) > 0 {
		base = base[:len(base)-1]
	}
	require.Equal(t, target, ch.CountTokens(base), "failed to build text with exactly %d tokens", target)
	return base
}
