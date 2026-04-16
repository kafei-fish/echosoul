package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config holds all application configuration, grouped by subsystem.
type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	LLM       LLMConfig       `mapstructure:"llm"`
	Embedding EmbeddingConfig `mapstructure:"embedding"`
	Milvus    MilvusConfig    `mapstructure:"milvus"`
	DB        DBConfig        `mapstructure:"db"`
	Chunker   ChunkerConfig   `mapstructure:"chunker"`
	Log       LogConfig       `mapstructure:"log"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Port   int    `mapstructure:"port"`
	APIKey string `mapstructure:"api_key"`
}

// LLMConfig holds settings for the chat completion LLM.
type LLMConfig struct {
	BaseURL string `mapstructure:"base_url"`
	APIKey  string `mapstructure:"api_key"`
	Model   string `mapstructure:"model"`
}

// EmbeddingConfig holds settings for the embedding model.
type EmbeddingConfig struct {
	BaseURL   string `mapstructure:"base_url"`
	APIKey    string `mapstructure:"api_key"`
	Model     string `mapstructure:"model"`
	Dimension int    `mapstructure:"dimension"`
}

// MilvusConfig holds settings for the Milvus vector database.
type MilvusConfig struct {
	Address        string `mapstructure:"address"`
	CollectionName string `mapstructure:"collection_name"`
}

// DBConfig holds settings for the SQLite metadata database.
type DBConfig struct {
	Path string `mapstructure:"path"`
}

// ChunkerConfig holds text chunking parameters.
type ChunkerConfig struct {
	ChunkSize    int `mapstructure:"chunk_size"`
	ChunkOverlap int `mapstructure:"chunk_overlap"`
}

// LogConfig holds logging settings.
type LogConfig struct {
	Level string `mapstructure:"level"`
}

// Load reads configuration from the given YAML file path and overlays
// environment variables prefixed with ECHOSOUL_ (e.g. ECHOSOUL_SERVER_PORT).
// If path is empty, only defaults and environment variables are used.
func Load(path string) (*Config, error) {
	v := viper.New()
	setDefaults(v)

	// Bind each default key to its corresponding env var.
	// Must be called after setDefaults so AllKeys() is populated.
	for _, key := range v.AllKeys() {
		envKey := "ECHOSOUL_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
		_ = v.BindEnv(key, envKey)
	}

	if path != "" {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config %q: %w", path, err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.api_key", "dev-key")

	v.SetDefault("llm.base_url", "https://api.deepseek.com/v1")
	v.SetDefault("llm.api_key", "")
	v.SetDefault("llm.model", "deepseek-chat")

	v.SetDefault("embedding.base_url", "https://api.deepseek.com/v1")
	v.SetDefault("embedding.api_key", "")
	v.SetDefault("embedding.model", "text-embedding-v3")
	v.SetDefault("embedding.dimension", 1024)

	v.SetDefault("milvus.address", "localhost:19530")
	v.SetDefault("milvus.collection_name", "echosoul_memories")

	v.SetDefault("db.path", "echosoul.db")

	v.SetDefault("chunker.chunk_size", 512)
	v.SetDefault("chunker.chunk_overlap", 64)

	v.SetDefault("log.level", "info")
}
