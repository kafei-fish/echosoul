# Implementation Plan: EchoSoul v0.1

> **状态**: 草稿 · 待人工审核
> **日期**: 2026-04-16
> **依据**: [docs/spec.md](./spec.md) v0.2

---

## Overview

分 6 个阶段、18 个任务，从零构建 EchoSoul 后端服务。
构建顺序遵循依赖图——**自底向上**：先打地基（pkg + domain），再建基础设施（infra），再组装管道（etl + rag），最后接通业务（usecase + api）。
每个 Checkpoint 后系统处于**可构建且可测试**的状态，任何阶段中止都不会留下半吊子代码。

---

## Dependency Graph（构建顺序依据）

```
go.mod + scaffold
    │
    ├─ pkg/config ─────────────────────────────────────────────────┐
    ├─ pkg/logger ─────────────────────────────────────────────────┤
    └─ pkg/errors ─────────────────────────────────────────────────┤
                                                                   │
    domain/entity ────────────────────────────────────────────────┤
    domain/repository (interfaces) ───────────────────────────────┤
                                    ▲                              │
    infra/db ──── implements ───────┤                              │
    infra/llm ────────────────────────── uses domain/entity        │
    infra/vectorstore ──────────────────                           │
                                                                   │
    rag/embed ◄─── infra/llm ─────────────────────────────────────┤
    etl/transform ◄─── domain/entity ─────────────────────────────┤
    etl/ingest + load ◄─── domain + rag/embed ────────────────────┤
    rag/vector ◄─── infra/vectorstore ────────────────────────────┤
    rag/retrieval ◄─── rag/vector + rag/embed ────────────────────┤
                                                                   │
    usecase/ingest ◄─── etl + rag/embed + rag/vector ─────────────┤
    usecase/query ◄─── rag/retrieval + infra/llm ─────────────────┤
                                                                   │
    api/dto + middleware ─────────────────────────────────────────┤
    api/http ◄─── usecase + dto + middleware ─────────────────────┤
    cmd/server/main.go ◄─── api + infra (手动 DI) ────────────────┘
```

---

## Architecture Decisions

- **手动依赖注入**（无 wire/fx）：`main.go` 中显式构造所有依赖，单人项目无需框架开销
- **OpenAI 兼容层**：同一个 `openai_compat.go` 通过 `base_url` 配置同时支持 DeepSeek 和 OpenAI
- **Milvus Go SDK**：直连本地 Docker Milvus standalone，无需额外代理
- **SQLite 无 ORM**：使用 `database/sql` + `modernc.org/sqlite`（纯 Go，无 cgo）
- **分块策略**：tiktoken 计算 512 token，64 token 重叠，RecursiveCharacterTextSplitter 风格

---

## Phase 1: 脚手架（Scaffold）

### Task 1: 初始化项目骨架

**Description:** 创建所有目录和空包占位文件（`doc.go`），初始化 `go.mod`，配置 `.gitignore`。建立项目的物理结构，让 `go build ./...` 从第一天起就能通过。

**Acceptance criteria:**
- [ ] `go.mod` 存在，module 路径为 `github.com/LiXiaolong/echosoul`，Go 版本 1.22
- [ ] 所有目录（cmd/、internal/、pkg/、api/、configs/、deployments/、test/、docs/）已创建
- [ ] 每个 Go 包目录有 `doc.go`（仅包声明），无实际代码
- [ ] `.gitignore` 包含 `bin/`、`*.db`、`config.local.yaml`、`.env`

**Verification:**
- [ ] `go build ./...` 零报错零警告
- [ ] `go vet ./...` 通过

**Dependencies:** None

**Files:**
- `go.mod`
- `cmd/server/doc.go`
- `internal/domain/entity/doc.go`、`internal/domain/repository/doc.go`
- `internal/usecase/ingest/doc.go`、`internal/usecase/query/doc.go`
- `internal/etl/ingest/doc.go`、`internal/etl/transform/doc.go`、`internal/etl/load/doc.go`
- `internal/rag/embed/doc.go`、`internal/rag/vector/doc.go`、`internal/rag/retrieval/doc.go`
- `internal/api/http/doc.go`、`internal/api/middleware/doc.go`、`internal/api/dto/doc.go`
- `internal/infra/db/doc.go`、`internal/infra/vectorstore/doc.go`、`internal/infra/llm/doc.go`
- `pkg/config/doc.go`、`pkg/logger/doc.go`、`pkg/errors/doc.go`
- `.gitignore`

**Scope:** M（多文件但内容极简）

---

### Task 2: pkg 层（config + logger + errors）

**Description:** 实现三个公共工具包。`config` 用 viper 加载 YAML + 环境变量；`logger` 初始化 `slog` JSON handler；`errors` 定义统一错误类型和哨兵错误。这三个包是后续所有层的前置依赖。

**Acceptance criteria:**
- [ ] `pkg/config.Load()` 能读取 `configs/config.yaml`，环境变量（`ECHOSOUL_` 前缀）可覆盖
- [ ] `pkg/logger.New()` 返回带 `slog.Logger`，JSON 格式，支持 level 配置
- [ ] `pkg/errors` 定义 `ErrNotFound`、`ErrInvalidInput`、`ErrInternal`，以及 `Is` 帮助函数
- [ ] 三个包均有单元测试，覆盖率 ≥ 80%

**Verification:**
- [ ] `go test ./pkg/...` 全部通过
- [ ] `go build ./...` 通过

**Dependencies:** Task 1

**Files:**
- `pkg/config/config.go` + `pkg/config/config_test.go`
- `pkg/logger/logger.go` + `pkg/logger/logger_test.go`
- `pkg/errors/errors.go` + `pkg/errors/errors_test.go`
- `configs/config.yaml`（含所有配置项的默认值）

**Scope:** M

---

## ✅ Checkpoint A：脚手架完成

```bash
go build ./...    # 通过
go test ./pkg/... # 全部通过
go vet ./...      # 无问题
```

---

## Phase 2: 领域层（Domain）

### Task 3: domain/entity（三个核心实体）

**Description:** 定义 `Document`、`Fragment`、`Memory` 三个领域实体。这是整个系统的"语言"——所有层都围绕这三个结构体流转数据。此包**零外部依赖**（仅标准库）。

**Acceptance criteria:**
- [ ] `Document`：ID、Title、Content、Source、CreatedAt、UpdatedAt
- [ ] `Fragment`：ID、DocumentID、Content、TokenCount、Index（分块顺序）、CreatedAt
- [ ] `Memory`：ID、FragmentID、Embedding（`[]float32`）、CollectionName、CreatedAt
- [ ] 所有字段有 JSON tag；ID 使用 `string`（UUID）
- [ ] 单元测试覆盖构造函数和基本验证

**Verification:**
- [ ] `go test ./internal/domain/entity/...` 通过
- [ ] `go build ./...` 通过（无循环依赖）

**Dependencies:** Task 1

**Files:**
- `internal/domain/entity/document.go`
- `internal/domain/entity/fragment.go`
- `internal/domain/entity/memory.go`
- `internal/domain/entity/entity_test.go`

**Scope:** S

---

### Task 4: domain/repository（仓储接口）

**Description:** 定义三个 repository interface，这是 Clean Architecture 的核心——infra 层实现这些接口，usecase 层通过接口调用，二者解耦。

**Acceptance criteria:**
- [ ] `DocumentRepository`: `Save`, `FindByID`, `FindAll`, `Delete`
- [ ] `FragmentRepository`: `SaveBatch`, `FindByDocumentID`, `DeleteByDocumentID`
- [ ] `MemoryRepository`: `Save`, `FindByDocumentID`（由 infra/vectorstore 实现，此处仅接口）
- [ ] 所有方法第一个参数为 `context.Context`
- [ ] 接口文件中有 `var _ XxxRepository = (*implCheck)(nil)` 风格编译时检查注释（文档用途）

**Verification:**
- [ ] `go build ./internal/domain/...` 通过
- [ ] 无任何外部 import

**Dependencies:** Task 3

**Files:**
- `internal/domain/repository/document.go`
- `internal/domain/repository/fragment.go`
- `internal/domain/repository/memory.go`

**Scope:** S

---

## ✅ Checkpoint B：领域层完成

```bash
go build ./...
go test ./internal/domain/...
# domain 包中无任何外部依赖（go mod graph 验证）
```

---

## Phase 3: 基础设施层（Infrastructure）

### Task 5: infra/db（SQLite + DocumentRepository 实现）

**Description:** 用 `modernc.org/sqlite`（纯 Go，无 cgo）实现 SQLite 连接、建表迁移，以及 `DocumentRepository` 和 `FragmentRepository` 接口实现。

**Acceptance criteria:**
- [ ] `NewSQLiteDB(dsn string)` 返回 `*sql.DB`，自动执行建表 DDL
- [ ] `DocumentRepoSQLite` 实现 `DocumentRepository` 全部方法
- [ ] `FragmentRepoSQLite` 实现 `FragmentRepository` 全部方法
- [ ] 使用 `database/sql` 原生 API，无 ORM
- [ ] 单元测试使用临时 SQLite 文件（`t.TempDir()`），测试后自动清理

**Verification:**
- [ ] `go test ./internal/infra/db/...` 全部通过
- [ ] 编译器检查接口实现（`var _ repository.DocumentRepository = (*DocumentRepoSQLite)(nil)`）

**Dependencies:** Task 3, Task 4

**Files:**
- `internal/infra/db/sqlite.go`（连接 + 迁移）
- `internal/infra/db/document_repo.go`
- `internal/infra/db/fragment_repo.go`
- `internal/infra/db/db_test.go`

**Scope:** M

---

### Task 6: infra/llm（OpenAI 兼容 LLM 客户端）

**Description:** 实现一个 HTTP 客户端，通过 OpenAI 兼容 API（`/v1/chat/completions`）调用 LLM。支持 DeepSeek（`api.deepseek.com`）和 OpenAI，通过配置 `base_url` 和 `api_key` 切换。

**Acceptance criteria:**
- [ ] `LLMClient` interface：`Complete(ctx, messages, opts) (string, error)`
- [ ] `OpenAICompatClient` 实现该接口，从 config 读取 `base_url`、`api_key`、`model`
- [ ] 支持流式响应（`stream: false` 模式即可，v1 不需要 SSE）
- [ ] 单元测试使用 `httptest.NewServer` mock LLM 接口，不发真实请求

**Verification:**
- [ ] `go test ./internal/infra/llm/...` 通过（含 mock server 测试）
- [ ] 编译器检查接口实现

**Dependencies:** Task 2（config）

**Files:**
- `internal/infra/llm/client.go`（interface）
- `internal/infra/llm/openai_compat.go`（实现）
- `internal/infra/llm/openai_compat_test.go`

**Scope:** S

---

### Task 7: infra/vectorstore（Milvus 客户端）

**Description:** 封装 Milvus Go SDK，提供集合（Collection）的创建、插入向量、搜索 Top-K 三个核心操作。Collection 名固定为 `echosoul_memories`，维度从配置读取（默认 1536，与 DeepSeek/OpenAI Embedding 维度一致）。

**Acceptance criteria:**
- [ ] `MilvusClient` 封装 `github.com/milvus-io/milvus-sdk-go/v2`
- [ ] `EnsureCollection(ctx, name, dim)` — 不存在则创建，已存在则跳过
- [ ] `Insert(ctx, name, vectors, payloads)` — 批量插入
- [ ] `Search(ctx, name, vec, topK)` — 返回 `[]SearchResult{ID, Score, Payload}`
- [ ] 单元测试使用接口 mock（不需要真实 Milvus，集成测试阶段再验证）

**Verification:**
- [ ] `go test ./internal/infra/vectorstore/...` 通过（mock 测试）
- [ ] `go build ./...` 通过

**Dependencies:** Task 2（config）

**Files:**
- `internal/infra/vectorstore/milvus_client.go`
- `internal/infra/vectorstore/milvus_client_test.go`

**Scope:** M

---

## ✅ Checkpoint C：基础设施层完成

```bash
go test ./internal/infra/...    # 所有单元测试通过（mock 外部服务）
go build ./...
# 检查：domain 包无外部依赖，infra 包不 import usecase/api
```

---

## Phase 4: 核心管道（ETL + RAG Pipelines）

### Task 8: rag/embed（Embedding 接口 + OpenAI 兼容实现）

**Description:** 定义 `Embedder` interface，实现基于 OpenAI 兼容 API 的 Embedding 生成（`/v1/embeddings`）。DeepSeek 提供 `text-embedding-v3`，维度 1024（配置可调）。

**Acceptance criteria:**
- [ ] `Embedder` interface：`Embed(ctx, text string) ([]float32, error)`
- [ ] `BatchEmbedder` interface：`EmbedBatch(ctx, texts []string) ([][]float32, error)`
- [ ] `OpenAICompatEmbedder` 实现两个接口，从配置读取 `base_url`、`api_key`、`model`
- [ ] 单元测试使用 `httptest.NewServer` mock

**Verification:**
- [ ] `go test ./internal/rag/embed/...` 通过

**Dependencies:** Task 2（config）

**Files:**
- `internal/rag/embed/embedder.go`（interfaces）
- `internal/rag/embed/openai_compat.go`
- `internal/rag/embed/openai_compat_test.go`

**Scope:** S

---

### Task 9: etl/transform（文本分块 + 清洗）

**Description:** 实现文本清洗（去除多余空白、控制字符）和分块（512 token 固定大小 + 64 token 重叠）。使用 `github.com/pkoukk/tiktoken-go` 进行 token 计数。

**Acceptance criteria:**
- [ ] `Cleaner.Clean(text string) string` — 标准化空白、去除零宽字符
- [ ] `Chunker.Chunk(text string) []string` — 返回 ≤512 token 的分块列表，相邻块有 64 token 重叠
- [ ] 边界测试：空字符串、单 token、恰好 512 token、超长文本（>10k token）
- [ ] 覆盖率 ≥ 85%

**Verification:**
- [ ] `go test ./internal/etl/transform/...` 通过，覆盖率达标
- [ ] 手动验证：1000 token 文本分出约 3 个块

**Dependencies:** Task 1

**Files:**
- `internal/etl/transform/cleaner.go` + `cleaner_test.go`
- `internal/etl/transform/chunker.go` + `chunker_test.go`

**Scope:** S

---

### Task 10: etl/ingest + etl/load（加载 + 写入）

**Description:** `ingest/loader.go` 接受文本内容（`string`）+ 元数据（title, source），构造 `Document` 实体；`load/writer.go` 将清洗后的 `Fragment` 列表批量写入 `FragmentRepository`。

**Acceptance criteria:**
- [ ] `Loader.Load(ctx, content, meta) (*entity.Document, error)` — 返回已保存的 Document
- [ ] `Writer.Write(ctx, docID, fragments) error` — 批量保存 Fragment
- [ ] 两者通过构造函数接收 repository 依赖（接口，可 mock）
- [ ] 单元测试使用手写 mock repository

**Verification:**
- [ ] `go test ./internal/etl/...` 通过

**Dependencies:** Task 3, Task 4, Task 9

**Files:**
- `internal/etl/ingest/loader.go` + `loader_test.go`
- `internal/etl/load/writer.go` + `writer_test.go`

**Scope:** S

---

### Task 11: rag/vector（VectorStore 接口 + Milvus 绑定）

**Description:** 定义 `VectorStore` interface，将 `infra/vectorstore/MilvusClient` 适配为该接口，并绑定到 `entity.Memory` 的存取。

**Acceptance criteria:**
- [ ] `VectorStore` interface：`Upsert(ctx, memories []*entity.Memory) error`、`Search(ctx, vec []float32, topK int) ([]*entity.Memory, error)`
- [ ] `MilvusVectorStore` 实现该接口，内部调用 `infra/vectorstore.MilvusClient`
- [ ] 同时实现 `domain/repository.MemoryRepository`（`Save` + `FindByDocumentID`）

**Verification:**
- [ ] `go test ./internal/rag/vector/...` 通过（mock MilvusClient）
- [ ] 编译器接口检查通过

**Dependencies:** Task 3, Task 4, Task 7

**Files:**
- `internal/rag/vector/store.go`（interface）
- `internal/rag/vector/milvus.go`（实现）
- `internal/rag/vector/milvus_test.go`

**Scope:** S

---

### Task 12: rag/retrieval（召回 + Prompt 组装）

**Description:** `Retriever` 接收问题文本，embed 后从 VectorStore 召回 Top-K Fragment，`PromptBuilder` 将召回结果拼装成 LLM prompt（system + context + question）。

**Acceptance criteria:**
- [ ] `Retriever.Retrieve(ctx, question string, topK int) ([]*entity.Fragment, error)`
- [ ] `PromptBuilder.Build(question string, fragments []*entity.Fragment) string`
- [ ] Prompt 模板：先注入 context fragments（带序号），再追加 question
- [ ] 单元测试 mock `Embedder` 和 `VectorStore`

**Verification:**
- [ ] `go test ./internal/rag/retrieval/...` 通过
- [ ] Prompt 输出格式符合预期（snapshot test）

**Dependencies:** Task 8, Task 11

**Files:**
- `internal/rag/retrieval/retriever.go` + `retriever_test.go`
- `internal/rag/retrieval/prompt.go` + `prompt_test.go`

**Scope:** S

---

## ✅ Checkpoint D：管道层完成

```bash
go test ./internal/etl/...
go test ./internal/rag/...
go build ./...
# 全部通过，无 data race（go test -race ./...）
```

---

## Phase 5: 用例层（Use Cases）

### Task 13: usecase/ingest

**Description:** 编排完整的文档入库流水线：接收原始文本 → Loader（保存 Document）→ Cleaner + Chunker（分块）→ Embedder（向量化）→ VectorStore（存入 Milvus）→ Writer（保存 Fragment 元数据）。

**Acceptance criteria:**
- [ ] `IngestUseCase.Execute(ctx, req IngestRequest) (*IngestResult, error)` 完成全链路
- [ ] `IngestRequest`：Title、Content、Source（可选）
- [ ] `IngestResult`：DocumentID、FragmentCount、EmbeddingDim
- [ ] 任意中间步骤失败时，已保存的 Document 被标记为 error 状态（不硬删除）
- [ ] 单元测试 mock 所有外部依赖，验证调用顺序

**Verification:**
- [ ] `go test ./internal/usecase/ingest/...` 通过
- [ ] mock 验证：Embedder 被调用了与分块数相同的次数

**Dependencies:** Task 10, Task 11, Task 8

**Files:**
- `internal/usecase/ingest/ingest.go`
- `internal/usecase/ingest/ingest_test.go`

**Scope:** M

---

### Task 14: usecase/query

**Description:** 编排 RAG 查询流水线：接收问题 → Retriever（embed + 召回）→ PromptBuilder（组装 prompt）→ LLMClient（调用 LLM）→ 返回答案。

**Acceptance criteria:**
- [ ] `QueryUseCase.Execute(ctx, req QueryRequest) (*QueryResult, error)`
- [ ] `QueryRequest`：Question、TopK（默认 5）、MaxTokens（默认 1024）
- [ ] `QueryResult`：Answer、Sources（召回的 Fragment ID 列表）、LatencyMs
- [ ] 召回为空时返回特定提示而非空答案
- [ ] 单元测试 mock Retriever + LLMClient

**Verification:**
- [ ] `go test ./internal/usecase/query/...` 通过
- [ ] 召回为空场景有专用测试用例

**Dependencies:** Task 12, Task 6

**Files:**
- `internal/usecase/query/query.go`
- `internal/usecase/query/query_test.go`

**Scope:** M

---

## ✅ Checkpoint E：用例层完成

```bash
go test ./internal/usecase/...
go test -race ./internal/...   # 无竞态
go build ./...
```

---

## Phase 6: API 层 + 装配（API & Wiring）

### Task 15: api/dto + api/middleware

**Description:** 定义 HTTP 请求/响应结构体（dto），实现 API Key 认证中间件和请求日志中间件（含 request_id、latency_ms）。

**Acceptance criteria:**
- [ ] `IngestRequest`、`IngestResponse`、`QueryRequest`、`QueryResponse` 结构体，含 JSON tag 和基础验证
- [ ] `AuthMiddleware`：从 `Authorization: Bearer <key>` 或 `X-API-Key` header 读取，与配置比较；失败返回 `401`
- [ ] `LoggingMiddleware`：注入 `request_id`（UUID），记录 method、path、status、latency_ms
- [ ] 中间件单元测试覆盖 401 场景和日志字段

**Verification:**
- [ ] `go test ./internal/api/...` 通过

**Dependencies:** Task 2（config, logger）

**Files:**
- `internal/api/dto/ingest.go`、`internal/api/dto/query.go`
- `internal/api/middleware/auth.go` + `auth_test.go`
- `internal/api/middleware/logging.go` + `logging_test.go`

**Scope:** M

---

### Task 16: api/http（chi router + handlers）

**Description:** 注册 chi 路由，实现两个 handler：`IngestHandler`（POST /v1/documents）和 `QueryHandler`（POST /v1/query）。Handler 仅做 decode/validate/encode，业务逻辑委托给 usecase。

**Acceptance criteria:**
- [ ] `POST /v1/documents`：解析 JSON body → 调用 `IngestUseCase` → 返回 `201 + IngestResponse`
- [ ] `POST /v1/query`：解析 JSON body → 调用 `QueryUseCase` → 返回 `200 + QueryResponse`
- [ ] `GET /health`：返回 `200 {"status":"ok"}`（无需认证）
- [ ] 请求体无效返回 `400`；usecase 返回 error 返回 `500`（错误信息不暴露内部细节）
- [ ] 使用 `httptest` 测试全部路由

**Verification:**
- [ ] `go test ./internal/api/http/...` 通过
- [ ] `curl localhost:8080/health` 返回 200（Task 17 完成后验证）

**Dependencies:** Task 13, Task 14, Task 15

**Files:**
- `internal/api/http/server.go`
- `internal/api/http/ingest_handler.go` + `ingest_handler_test.go`
- `internal/api/http/query_handler.go` + `query_handler_test.go`

**Scope:** M

---

### Task 17: cmd/server + deployments（装配 + 容器化）

**Description:** `main.go` 手动装配所有依赖并启动 HTTP 服务。`docker-compose.yaml` 启动 Milvus standalone + etcd + MinIO（Milvus 所需）。提供完整的 `config.yaml` 样例。

**Acceptance criteria:**
- [ ] `main.go`：加载 config → 初始化 logger → 连接 SQLite → 连接 Milvus → 构造所有 use case → 启动 chi server
- [ ] 优雅关闭：捕获 `SIGINT`/`SIGTERM`，`ctx` 超时 5s 后强制退出
- [ ] `docker-compose.yaml` 包含 etcd、minio、milvus-standalone 三个服务（官方 Milvus 推荐配置）
- [ ] `configs/config.yaml` 包含全部配置项及注释

**Verification:**
- [ ] `go build -o bin/echosoul ./cmd/server` 成功
- [ ] `docker compose up -d` + `./bin/echosoul` 启动无报错
- [ ] `curl localhost:8080/health` → `{"status":"ok"}`
- [ ] `curl -H "X-API-Key: test" localhost:8080/v1/documents -d '{"title":"t","content":"hello world"}'` → `201`

**Dependencies:** Task 16, Task 5, Task 6, Task 7

**Files:**
- `cmd/server/main.go`
- `deployments/docker-compose.yaml`
- `deployments/Dockerfile`
- `configs/config.yaml`

**Scope:** M

---

## ✅ Checkpoint F：系统可运行（手动验收）

```bash
go build ./...
go test ./...                           # 全部单元测试通过
docker compose -f deployments/docker-compose.yaml up -d
./bin/echosoul

# 手动 smoke test：
curl localhost:8080/health
curl -X POST localhost:8080/v1/documents \
  -H "X-API-Key: dev-key" \
  -H "Content-Type: application/json" \
  -d '{"title":"Test","content":"EchoSoul is a digital twin system."}'

curl -X POST localhost:8080/v1/query \
  -H "X-API-Key: dev-key" \
  -H "Content-Type: application/json" \
  -d '{"question":"What is EchoSoul?"}'
```

---

## Phase 7: 集成测试（Integration Tests）

### Task 18: 端到端集成测试

**Description:** 使用真实 SQLite（临时文件）+ 真实 Milvus（`dockertest` 启动容器）+ mock LLM（`httptest`），验证 ingest → query 全链路。

**Acceptance criteria:**
- [ ] `TestIngestAndQuery`：上传文档 → 查询 → 验证答案包含原始内容中的关键词
- [ ] `TestAuthRequired`：无 API Key 请求返回 401
- [ ] `TestHealthCheck`：GET /health 返回 200
- [ ] 测试有 build tag `//go:build integration`，普通 `go test ./...` 不触发

**Verification:**
- [ ] `go test -tags integration ./test/integration/...` 通过（需 Docker）

**Dependencies:** Task 17

**Files:**
- `test/integration/ingest_test.go`
- `test/integration/query_test.go`
- `test/integration/helpers_test.go`

**Scope:** M

---

## ✅ Final Checkpoint：发布就绪

```bash
go test ./...                              # 单元测试全通过
go test -tags integration ./test/...      # 集成测试全通过
go test -race ./...                       # 无竞态
golangci-lint run ./...                   # 无 lint 问题
go build -o bin/echosoul ./cmd/server     # 构建成功
```

---

## Risks and Mitigations

| 风险 | 影响 | 缓解策略 |
|------|------|----------|
| Milvus Docker 镜像体积大（~1GB），本地启动慢 | 中 | Task 7 先用 mock 测试；集成测试阶段再起容器 |
| DeepSeek API 在网络不稳时超时 | 中 | infra/llm 实现 retry（3次，指数退避）；单元测试用 mock |
| tiktoken-go 与 Python tiktoken 结果略有差异 | 低 | 测试固定 token 计数输出，不跨语言对比 |
| SQLite 在高并发写入时锁竞争 | 低 | 单用户本地部署，WAL 模式足够；生产再迁 PostgreSQL |
| Milvus Go SDK API 变更 | 低 | 锁定版本（go.sum），升级前看 changelog |

---

## Open Questions

> 进入实现前无待确认问题。如有变更请先更新 spec.md。
