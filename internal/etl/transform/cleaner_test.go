package transform_test

import (
	"testing"

	"github.com/LiXiaolong/echosoul/internal/etl/transform"
	"github.com/stretchr/testify/assert"
)

func TestClean(t *testing.T) {
	c := transform.NewCleaner()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		// --- basic ---
		{"empty string", "", ""},
		{"already clean", "hello world", "hello world"},
		{"single word", "hello", "hello"},

		// --- whitespace collapse ---
		{"multiple spaces", "hello   world", "hello world"},
		{"tabs to space", "hello\tworld", "hello world"},
		{"mixed spaces and tabs", "hello \t \t world", "hello world"},
		{"leading trailing spaces", "  hello  ", "hello"},

		// --- newline normalisation ---
		{"preserve single newline", "line1\nline2", "line1\nline2"},
		{"collapse multiple newlines", "line1\n\n\nline2", "line1\nline2"},
		{"carriage return + newline", "hello\r\nworld", "hello\nworld"},
		{"lone carriage return", "hello\rworld", "hello\nworld"},
		{"blank lines with spaces", "hello\n   \n   \nworld", "hello\nworld"},
		{"newlines at start and end", "\n\nhello\n\n", "hello"},

		// --- zero-width characters ---
		{"ZWSP", "hello\u200Bworld", "helloworld"},
		{"BOM", "\uFEFFhello", "hello"},
		{"ZWJ", "hello\u200Dworld", "helloworld"},
		{"ZWNJ", "hello\u200Cworld", "helloworld"},
		{"LRM and RLM", "\u200Ehello\u200F", "hello"},
		{"word joiner", "hello\u2060world", "helloworld"},

		// --- control characters ---
		{"null byte", "hello\x00world", "helloworld"},
		{"bell and backspace", "hello\x07\x08world", "helloworld"},
		{"form feed and vertical tab", "hello\x0C\x0Bworld", "helloworld"},
		{"mixed control", "\x01\x02hello\x03\x04", "hello"},

		// --- combined ---
		{
			"kitchen sink",
			"  \uFEFF hello\u200B  \t world \r\n\r\n \x00 foo \n\n\n  bar  ",
			"hello world\nfoo\nbar",
		},

		// --- emoji and multilingual ---
		{"emoji preserved", "hello 🎉 world", "hello 🎉 world"},
		{"CJK preserved", "你好  世界", "你好 世界"},
		{"Japanese preserved", "こんにちは\n\n世界", "こんにちは\n世界"},
		{"accented chars", "café résumé", "café résumé"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.Clean(tt.input)
			assert.Equal(t, tt.want, got)
		})
	}
}
