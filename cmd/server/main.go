package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LiXiaolong/echosoul/internal/api/handler"
	"github.com/LiXiaolong/echosoul/internal/api/middleware"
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
	"github.com/LiXiaolong/echosoul/pkg/config"
	pkglogger "github.com/LiXiaolong/echosoul/pkg/logger"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// ── 1. Config ────────────────────────────────────────────────
	cfgPath := os.Getenv("ECHOSOUL_CONFIG")
	if cfgPath == "" {
		cfgPath = "configs/config.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// ── 2. Logger ────────────────────────────────────────────────
	log := pkglogger.New(cfg.Log.Level)
	slog.SetDefault(log)
	log.Info("starting echosoul", "port", cfg.Server.Port)

	// ── 3. SQLite ────────────────────────────────────────────────
	db, err := infradb.NewSQLiteDB(cfg.DB.Path)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()
	log.Info("sqlite connected", "path", cfg.DB.Path)

	// ── 4. Milvus ────────────────────────────────────────────────
	milvusCtx, milvusCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer milvusCancel()
	milvusClient, err := vectorstore.NewMilvusClient(milvusCtx, cfg.Milvus.Address)
	if err != nil {
		return fmt.Errorf("connect milvus: %w", err)
	}
	log.Info("milvus connected", "address", cfg.Milvus.Address)

	// ── 5. Repositories (domain layer) ───────────────────────────
	docRepo := infradb.NewDocumentRepo(db)
	fragRepo := infradb.NewFragmentRepo(db)

	// ── 6. VectorStore (implements MemoryRepository) ─────────────
	vecStore := vector.NewMilvusVectorStore(milvusClient, cfg.Milvus.CollectionName, cfg.Embedding.Dimension)

	// ── 7. Embedder + LLM Client ────────────────────────────────
	embeddingAPIKey := cfg.Embedding.APIKey
	if embeddingAPIKey == "" {
		embeddingAPIKey = cfg.LLM.APIKey // fall back to shared key
	}
	embedder := embed.NewOpenAICompatEmbedder(cfg.Embedding.BaseURL, embeddingAPIKey, cfg.Embedding.Model)
	llmClient := llm.NewOpenAICompatClient(cfg.LLM.BaseURL, cfg.LLM.APIKey, cfg.LLM.Model)

	// ── 8. ETL Pipeline ─────────────────────────────────────────
	cleaner := transform.NewCleaner()
	chunker, err := transform.NewChunker(cfg.Chunker.ChunkSize, cfg.Chunker.ChunkOverlap)
	if err != nil {
		return fmt.Errorf("init chunker: %w", err)
	}
	loader := etlingest.NewDocumentLoader(docRepo)
	writer := load.NewFragmentWriter(fragRepo, chunker)

	// ── 9. Use Cases ─────────────────────────────────────────────
	ingestUC := usecaseingest.NewIngestUseCase(loader, cleaner, chunker, embedder, vecStore, writer, log)

	retriever := retrieval.NewRetriever(embedder, vecStore, fragRepo)
	promptBuilder := retrieval.NewPromptBuilder()
	queryUC := usecasequery.NewQueryUseCase(retriever, promptBuilder, llmClient)

	// ── 10. Middleware + Router ───────────────────────────────────
	authMW := middleware.Auth(cfg.Server.APIKey)
	logMW := middleware.Logging(log)
	router := handler.NewRouter(ingestUC, queryUC, authMW, logMW)

	// ── 11. HTTP Server + Graceful Shutdown ──────────────────────
	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("http server listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	// Wait for interrupt signal.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		log.Info("received signal, shutting down", "signal", sig)
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
	}

	// Graceful shutdown with 5s timeout.
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutCancel()

	if err := srv.Shutdown(shutCtx); err != nil {
		log.Error("http shutdown error", "error", err)
	}

	// Close infrastructure.
	db.Close()
	log.Info("echosoul stopped")
	return nil
}
