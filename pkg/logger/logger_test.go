package logger_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LiXiaolong/echosoul/pkg/logger"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_ReturnsLogger(t *testing.T) {
	l := logger.New("info")
	assert.NotNil(t, l)
}

func TestNew_AllLevels(t *testing.T) {
	levels := []string{"debug", "info", "warn", "warning", "error", "unknown"}
	for _, level := range levels {
		l := logger.New(level)
		assert.NotNil(t, l, "level=%s should produce a non-nil logger", level)
	}
}

func TestNew_OutputsJSON(t *testing.T) {
	var buf bytes.Buffer
	l := logger.New("debug", &buf)
	l.Info("hello", "key", "value")

	output := buf.String()
	require.NotEmpty(t, output)

	// Each line must be valid JSON.
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var m map[string]any
		assert.NoError(t, json.Unmarshal([]byte(line), &m), "output must be valid JSON")
		assert.Equal(t, "hello", m["msg"])
		assert.Equal(t, "value", m["key"])
	}
}

func TestNew_LevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	l := logger.New("warn", &buf)

	l.Debug("should be suppressed")
	l.Info("also suppressed")
	l.Warn("visible")

	output := buf.String()
	assert.NotContains(t, output, "should be suppressed")
	assert.NotContains(t, output, "also suppressed")
	assert.Contains(t, output, "visible")
}
