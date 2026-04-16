package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LiXiaolong/echosoul/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)

	assert.Equal(t, 8080, cfg.Server.Port)
	assert.Equal(t, "dev-key", cfg.Server.APIKey)
	assert.Equal(t, 512, cfg.Chunker.ChunkSize)
	assert.Equal(t, 64, cfg.Chunker.ChunkOverlap)
	assert.Equal(t, 1024, cfg.Embedding.Dimension)
	assert.Equal(t, "echosoul_memories", cfg.Milvus.CollectionName)
	assert.Equal(t, "localhost:19530", cfg.Milvus.Address)
	assert.Equal(t, "echosoul.db", cfg.DB.Path)
	assert.Equal(t, "info", cfg.Log.Level)
	assert.Equal(t, "deepseek-chat", cfg.LLM.Model)
}

func TestLoad_FromFile(t *testing.T) {
	yaml := `
server:
  port: 9090
  api_key: "test-key"
log:
  level: "debug"
`
	f := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(f, []byte(yaml), 0o600))

	cfg, err := config.Load(f)
	require.NoError(t, err)

	assert.Equal(t, 9090, cfg.Server.Port)
	assert.Equal(t, "test-key", cfg.Server.APIKey)
	assert.Equal(t, "debug", cfg.Log.Level)
	// Unset fields still carry defaults.
	assert.Equal(t, 512, cfg.Chunker.ChunkSize)
	assert.Equal(t, "deepseek-chat", cfg.LLM.Model)
}

func TestLoad_EnvOverride(t *testing.T) {
	t.Setenv("ECHOSOUL_SERVER_PORT", "7777")
	t.Setenv("ECHOSOUL_LOG_LEVEL", "warn")

	cfg, err := config.Load("")
	require.NoError(t, err)

	assert.Equal(t, 7777, cfg.Server.Port)
	assert.Equal(t, "warn", cfg.Log.Level)
}

func TestLoad_InvalidFile(t *testing.T) {
	_, err := config.Load("/nonexistent/path/config.yaml")
	assert.Error(t, err)
}
