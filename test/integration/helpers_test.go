//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/ory/dockertest/v3"
	"github.com/ory/dockertest/v3/docker"
	"github.com/stretchr/testify/require"

	"github.com/LiXiaolong/echosoul/internal/api/handler"
	"github.com/LiXiaolong/echosoul/internal/api/middleware"
	"github.com/LiXiaolong/echosoul/internal/domain/entity"
	infradb "github.com/LiXiaolong/echosoul/internal/infra/db"
	"github.com/LiXiaolong/echosoul/internal/infra/llm"
	"github.com/LiXiaolong/echosoul/internal/infra/vectorstore"
	etlingest "github.com/LiXiaolong/echosoul/internal/etl/ingest"
	"github.com/LiXiaolong/echosoul/internal/etl/load"
	"github.com/LiXiaolong/echosoul/internal/etl/transform"
	"github.com/LiXiaolong/echosoul/internal/rag/embed"
	"github.com/LiXiaolong/echosoul/internal/rag/retrieval"
	"github.com/LiXiaolong/echosoul/internal/rag/vector"
	usecaseingest "github.com/LiXiaolong/echosoul/internal/usecase/ingest"
	usecasequery "github.com/LiXiaolong/echosoul/internal/usecase/query"
)

const (
	testAPIKey  = "integration-test-key"
	testEmbDim  = 128
)

// =====================================================================
// testEnv — holds the wired router and optional infrastructure handles
// =====================================================================

type testEnv struct {
	Router http.Handler
}

// =====================================================================
// setupLiteEnv — no Docker, mocks Milvus; for health/auth/validation
// =====================================================================

func setupLiteEnv(t *testing.T) *testEnv {
	t.Helper()

	mockLLM := startMockLLM(t)
	db := openTempDB(t)
	log := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))

	docRepo := infradb.NewDocumentRepo(db)
	fragRepo := infradb.NewFragmentRepo(db)

	// Use a mock-backed MilvusVectorStore (newTestClient trick from Task 7).
	// Since MilvusVectorStore accepts the milvusClient interface, we build
	// a real MilvusVectorStore backed by an in-process mock via our
	// infra/vectorstore package's exported constructor — but we can't reach
	// the unexported newTestClient from outside the package.
	//
	// Instead, for the lite env we use a thin mock that satisfies
	// vector.VectorStore directly.
	mockStore := &mockVectorStore{}

	embedder := embed.NewOpenAICompatEmbedder(mockLLM.URL, "fake", "m")
	llmClient := llm.NewOpenAICompatClient(mockLLM.URL, "fake", "m")

	cleaner := transform.NewCleaner()
	chunker, err := transform.NewChunker(512, 64)
	require.NoError(t, err)
	loader := etlingest.NewDocumentLoader(docRepo)
	writer := load.NewFragmentWriter(fragRepo, chunker)

	ingestUC := usecaseingest.NewIngestUseCase(loader, cleaner, chunker, embedder, mockStore, writer, log)
	retriever := retrieval.NewRetriever(embedder, mockStore, fragRepo)
	queryUC := usecasequery.NewQueryUseCase(retriever, retrieval.NewPromptBuilder(), llmClient)

	router := handler.NewRouter(ingestUC, queryUC,
		middleware.Auth(testAPIKey), middleware.Logging(log))

	return &testEnv{Router: router}
}

// =====================================================================
// setupFullEnv — real Milvus via Docker; for end-to-end tests
// =====================================================================

func setupFullEnv(t *testing.T) *testEnv {
	t.Helper()

	// ── 1. Docker pool ──────────────────────────────────────────
	endpoint := ""
	if runtime.GOOS == "windows" {
		endpoint = "npipe:////./pipe/docker_engine"
	}
	pool, err := dockertest.NewPool(endpoint)
	if err != nil {
		t.Skipf("Docker not available, skipping: %v", err)
	}
	if err := pool.Client.Ping(); err != nil {
		t.Skipf("Docker daemon not responding, skipping: %v", err)
	}
	pool.MaxWait = 120 * time.Second

	// ── 2. Milvus container ─────────────────────────────────────
	resource, err := pool.RunWithOptions(&dockertest.RunOptions{
		Repository: "milvusdb/milvus",
		Tag:        "v2.3.4",
		Cmd:        []string{"milvus", "run", "standalone"},
		Env: []string{
			"ETCD_USE_EMBED=true",
			"COMMON_STORAGETYPE=local",
		},
		ExposedPorts: []string{"19530/tcp"},
	}, func(config *docker.HostConfig) {
		config.AutoRemove = true
		config.RestartPolicy = docker.RestartPolicy{Name: "no"}
	})
	if err != nil {
		t.Skipf("Could not start Milvus container: %v", err)
	}
	t.Cleanup(func() { _ = pool.Purge(resource) })

	milvusAddr := fmt.Sprintf("localhost:%s", resource.GetPort("19530/tcp"))
	t.Logf("milvus at %s", milvusAddr)

	// Wait for Milvus gRPC to become ready.
	var milvusClient *vectorstore.MilvusClient
	err = pool.Retry(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		c, e := vectorstore.NewMilvusClient(ctx, milvusAddr)
		if e != nil {
			return e
		}
		milvusClient = c
		return nil
	})
	if err != nil {
		t.Skipf("Milvus did not become ready: %v", err)
	}

	// ── 3. Mock LLM + SQLite + wire ─────────────────────────────
	mockLLM := startMockLLM(t)
	db := openTempDB(t)
	log := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))

	docRepo := infradb.NewDocumentRepo(db)
	fragRepo := infradb.NewFragmentRepo(db)
	vecStore := vector.NewMilvusVectorStore(milvusClient, "integration_test", testEmbDim)

	embedder := embed.NewOpenAICompatEmbedder(mockLLM.URL, "fake", "m")
	llmClient := llm.NewOpenAICompatClient(mockLLM.URL, "fake", "m")

	cleaner := transform.NewCleaner()
	chunker, err := transform.NewChunker(512, 64)
	require.NoError(t, err)
	loader := etlingest.NewDocumentLoader(docRepo)
	writer := load.NewFragmentWriter(fragRepo, chunker)

	ingestUC := usecaseingest.NewIngestUseCase(loader, cleaner, chunker, embedder, vecStore, writer, log)
	retriever := retrieval.NewRetriever(embedder, vecStore, fragRepo)
	queryUC := usecasequery.NewQueryUseCase(retriever, retrieval.NewPromptBuilder(), llmClient)

	router := handler.NewRouter(ingestUC, queryUC,
		middleware.Auth(testAPIKey), middleware.Logging(log))

	return &testEnv{Router: router}
}

// =====================================================================
// shared infrastructure helpers
// =====================================================================

func startMockLLM(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/embeddings":
			var req struct{ Input any `json:"input"` }
			_ = json.Unmarshal(body, &req)
			count := 1
			if arr, ok := req.Input.([]any); ok {
				count = len(arr)
			}
			data := make([]map[string]any, count)
			for i := range data {
				data[i] = map[string]any{
					"index":     i,
					"embedding": make([]float64, testEmbDim),
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})

		case "/chat/completions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{
						"role":    "assistant",
						"content": "EchoSoul is a personal digital twin. INTEGRATION_TEST_MARKER",
					},
				}},
			})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func openTempDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "integration.db")
	db, err := infradb.NewSQLiteDB(path)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

// doRequest sends an HTTP request to the test router.
func doRequest(t *testing.T, env *testEnv, method, path string, body any, apiKey string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	rr := httptest.NewRecorder()
	env.Router.ServeHTTP(rr, req)
	return rr
}

// =====================================================================
// mockVectorStore — in-memory, for lite env (no Docker needed)
// =====================================================================

type mockVectorStore struct {
	memories []*entity.Memory
}

func (m *mockVectorStore) Upsert(_ context.Context, mems []*entity.Memory) error {
	m.memories = append(m.memories, mems...)
	return nil
}

func (m *mockVectorStore) Search(_ context.Context, _ []float32, topK int) ([]*entity.Memory, error) {
	if topK > len(m.memories) {
		topK = len(m.memories)
	}
	return m.memories[:topK], nil
}
