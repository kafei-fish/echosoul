package transform

import (
	"regexp"
	"strings"
	"unicode"
)

var reHorizWS = regexp.MustCompile(`[ \t]+`)

// Cleaner normalises raw text by stripping zero-width / control characters
// and collapsing redundant whitespace.
type Cleaner struct{}

func NewCleaner() *Cleaner { return &Cleaner{} }

// Clean applies the full cleaning pipeline:
//  1. Normalise line endings (\r\n / \r → \n)
//  2. Remove zero-width and illegal control characters
//  3. Collapse horizontal whitespace → single space per line
//  4. Drop empty lines (multiple \n → single \n)
//  5. Trim leading / trailing whitespace
func (c *Cleaner) Clean(text string) string {
	// 1. Line endings
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	// 2. Zero-width + control chars (keep \n and \t; tabs are collapsed later)
	text = strings.Map(func(r rune) rune {
		if isZeroWidth(r) {
			return -1
		}
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)

	// 3-4. Process line by line: collapse spaces, trim, drop blanks
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = reHorizWS.ReplaceAllString(line, " ")
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}

	// 5. Join with single newlines and final trim
	return strings.Join(out, "\n")
}

func isZeroWidth(r rune) bool {
	switch r {
	case '\u200B', // Zero Width Space
		'\u200C', // Zero Width Non-Joiner
		'\u200D', // Zero Width Joiner
		'\uFEFF', // BOM / Zero Width No-Break Space
		'\u200E', // Left-to-Right Mark
		'\u200F', // Right-to-Left Mark
		'\u2060', // Word Joiner
		'\u2061', // Function Application
		'\u2062', // Invisible Times
		'\u2063', // Invisible Separator
		'\u2064': // Invisible Plus
		return true
	}
	return false
}
