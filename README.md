# EchoSoul

Personal Digital Twin System — a Go backend that ingests your personal data, vectorises it, and answers questions in your voice using RAG (Retrieval-Augmented Generation).

## Architecture

```
cmd/server/main.go          ← entry point, manual DI
│
├── internal/api/            ← HTTP handlers (chi v5) + middleware (auth, logging)
├── internal/usecase/        ← business orchestration (IngestUseCase, QueryUseCase)
├── internal/domain/         ← entities + repository interfaces (zero dependencies)
├── internal/etl/            ← data pipeline: clean → chunk → load
├── internal/rag/            ← embed → vector search → retrieval → prompt
├── internal/infra/          ← SQLite, Milvus, OpenAI-compatible LLM client
│
└── pkg/                     ← config, logger, errors (reusable utilities)
```

**Design principles**: Clean Architecture, Standard Go Project Layout, manual dependency injection, thin HTTP handlers.

## Tech Stack

| Component | Choice |
|-----------|--------|
| Language | Go 1.22+ |
| HTTP | [chi](https://github.com/go-chi/chi) v5 |
| Vector DB | [Milvus](https://milvus.io/) Standalone (Docker) |
| Metadata DB | SQLite via [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) (pure Go, no CGO) |
| LLM | DeepSeek API / OpenAI-compatible (switchable via `base_url`) |
| Embedding | OpenAI-compatible `/v1/embeddings` endpoint |
| Chunking | [tiktoken-go](https://github.com/pkoukk/tiktoken-go) cl100k_base, 512 tokens + 64 overlap |
| Config | [Viper](https://github.com/spf13/viper) (YAML + `ECHOSOUL_` env vars) |

## Quick Start

### Prerequisites

- Go 1.22+
- Docker & Docker Compose (for Milvus)
- A DeepSeek or OpenAI API key

### 1. Start infrastructure

```bash
docker compose -f deployments/docker-compose.yaml up -d
```

This starts Milvus (+ etcd + MinIO) and exposes gRPC on port `19530`.

### 2. Configure

```bash
cp configs/config.yaml configs/config.local.yaml
# Edit config.local.yaml: set llm.api_key, embedding.api_key, server.api_key
```

Or use environment variables:

```bash
export ECHOSOUL_LLM_API_KEY=sk-your-key
export ECHOSOUL_SERVER_API_KEY=your-production-key
```

### 3. Run

```bash
go run ./cmd/server
# or
go build -o bin/echosoul ./cmd/server && ./bin/echosoul
```

### 4. Test the API

```bash
# Health check (no auth required)
curl http://localhost:8080/health

# Ingest a document
curl -X POST http://localhost:8080/v1/documents \
  -H "X-API-Key: dev-key" \
  -H "Content-Type: application/json" \
  -d '{"title": "About Go", "content": "Go is a compiled language created by Google.", "source": "manual"}'

# Query
curl -X POST http://localhost:8080/v1/query \
  -H "X-API-Key: dev-key" \
  -H "Content-Type: application/json" \
  -d '{"question": "What is Go?", "top_k": 5}'
```

## API Endpoints

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/health` | No | Health check, returns `{"status": "ok"}` |
| `POST` | `/v1/documents` | Yes | Ingest a document (clean, chunk, embed, store) |
| `POST` | `/v1/query` | Yes | RAG query (retrieve, prompt, LLM answer) |

**Authentication**: `Authorization: Bearer <key>` or `X-API-Key: <key>` header.

## Project Structure

```
EchoSoul/
├── cmd/server/              # Entry point, wires all dependencies
├── internal/
│   ├── api/handler/         # chi routes + HTTP handlers
│   ├── api/middleware/       # Auth (API key) + Logging (request_id, latency)
│   ├── api/dto/             # Request/Response types
│   ├── domain/entity/       # Document, Fragment, Memory
│   ├── domain/repository/   # Repository interfaces
│   ├── usecase/ingest/      # Ingest pipeline orchestration
│   ├── usecase/query/       # RAG query orchestration
│   ├── etl/ingest/          # Document loader
│   ├── etl/transform/       # Text cleaner + token-aware chunker
│   ├── etl/load/            # Fragment writer
│   ├── rag/embed/           # Embedding client (OpenAI-compatible)
│   ├── rag/vector/          # VectorStore interface + Milvus adapter
│   ├── rag/retrieval/       # Retriever + PromptBuilder
│   ├── infra/db/            # SQLite repositories
│   ├── infra/llm/           # LLM client (OpenAI-compatible)
│   └── infra/vectorstore/   # Milvus SDK wrapper
├── pkg/config/              # Viper-based config loader
├── pkg/logger/              # slog JSON logger
├── pkg/errors/              # Sentinel errors
├── configs/                 # YAML configuration
├── deployments/             # Dockerfile + docker-compose.yaml
├── test/integration/        # End-to-end tests (dockertest)
└── docs/                    # Spec + implementation plan
```

## Testing

```bash
# Unit tests (no Docker required)
go test ./...

# Integration tests (requires Docker)
go test -tags integration -v ./test/integration/...

# With coverage
go test ./... -cover

# Race detection
go test -race ./...
```

## Configuration

All values in `configs/config.yaml` can be overridden with `ECHOSOUL_` prefixed environment variables:

| Config Key | Env Var | Default |
|------------|---------|---------|
| `server.port` | `ECHOSOUL_SERVER_PORT` | `8080` |
| `server.api_key` | `ECHOSOUL_SERVER_API_KEY` | `dev-key` |
| `llm.base_url` | `ECHOSOUL_LLM_BASE_URL` | `https://api.deepseek.com/v1` |
| `llm.api_key` | `ECHOSOUL_LLM_API_KEY` | (empty) |
| `llm.model` | `ECHOSOUL_LLM_MODEL` | `deepseek-chat` |
| `embedding.dimension` | `ECHOSOUL_EMBEDDING_DIMENSION` | `1024` |
| `milvus.address` | `ECHOSOUL_MILVUS_ADDRESS` | `localhost:19530` |
| `db.path` | `ECHOSOUL_DB_PATH` | `echosoul.db` |
| `chunker.chunk_size` | `ECHOSOUL_CHUNKER_CHUNK_SIZE` | `512` |
| `chunker.chunk_overlap` | `ECHOSOUL_CHUNKER_CHUNK_OVERLAP` | `64` |

## License

MIT
