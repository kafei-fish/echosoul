# Spec: EchoSoul — 个人数字孪生系统

> **状态**: **已确认 · 进入 Plan 阶段**
> **版本**: v0.2
> **日期**: 2026-04-16

---

## Objective

**构建什么**：EchoSoul 是一个个人数字孪生后端服务。它从多数据源（文本、笔记、聊天记录等）采集用户的个人数据，经过 ETL 清洗与向量化，存入向量数据库，再通过 RAG（检索增强生成）管道让 LLM 能够以"用户的语气和记忆"回答问题或生成内容。

**为什么**：个人知识库工具（Notion、Obsidian）无法"说话"；通用 LLM 不了解你的个人经历。EchoSoul 弥合这一鸿沟——让你的数字孪生能代表你思考和表达。

**用户**：个人开发者 / 研究者（单用户本地部署为主）。

**成功标准**：
- 用户可通过 HTTP API 上传一批文本文档
- 系统自动完成分块 → Embedding → 写入向量库
- 用户可通过 `/query` 接口提问，系统召回相关片段并调用 LLM 返回带上下文的回答
- 整个链路端到端延迟 < 5s（P95，本地网络）
- 所有接口有 API Key 保护

---

## Tech Stack

| 层次 | 选型 | 版本/备注 |
|------|------|----------|
| 语言 | Go | 1.22+ |
| HTTP 框架 | [chi](https://github.com/go-chi/chi) | v5，轻量、符合标准库风格 |
| 配置 | [viper](https://github.com/spf13/viper) | YAML + 环境变量覆盖 |
| 日志 | `log/slog` | Go 标准库，结构化 JSON 输出 |
| 向量库 | Milvus Standalone (Docker) | Go SDK，本地 Docker 轻量部署 |
| Embedding | OpenAI-compatible API | 接口抽象，默认接 DeepSeek embedding endpoint |
| LLM | DeepSeek API + OpenAI 兼容接口 | 同一 client 切换 base_url，国内直连顺畅 |
| 关系型 DB | SQLite（开发） / PostgreSQL（生产） | 存储元数据与文档索引 |
| 测试 | `testing` 标准库 + `testify` | 单元测试；集成测试用 `dockertest` |
| 容器 | Docker + Docker Compose | 本地开发环境 |

---

## Commands

```bash
# 开发
go run ./cmd/server                         # 启动服务（读 configs/config.local.yaml）

# 构建
go build -o bin/echosoul ./cmd/server       # 生成可执行文件

# 测试
go test ./...                               # 所有单元测试
go test ./test/integration/...             # 集成测试（需 Docker）
go test -race ./...                        # 竞态检测

# 代码检查
golangci-lint run ./...                     # lint（需安装 golangci-lint）

# 基础设施（本地开发）
docker compose -f deployments/docker-compose.yaml up -d    # 启动 Milvus + etcd + MinIO
docker compose -f deployments/docker-compose.yaml down     # 停止

# 生成（未来）
go generate ./...                           # 生成 mock / OpenAPI client
```

---

## Project Structure

```
EchoSoul/
├── cmd/
│   └── server/
│       └── main.go               # 唯一入口：wire 依赖、启动 HTTP server
│
├── internal/                     # 包外不可见（go 编译器强制）
│   │
│   ├── domain/                   # 【最内层】领域模型，零外部依赖
│   │   ├── entity/
│   │   │   ├── document.go       # Document（原始文档）
│   │   │   ├── fragment.go       # Fragment（分块后的文本片段）
│   │   │   └── memory.go         # Memory（已向量化的记忆条目）
│   │   └── repository/
│   │       ├── document.go       # DocumentRepository interface
│   │       ├── fragment.go       # FragmentRepository interface
│   │       └── memory.go         # MemoryRepository interface
│   │
│   ├── usecase/                  # 应用业务规则，编排 domain + infra
│   │   ├── ingest/
│   │   │   └── ingest.go         # IngestUseCase: 接收文档 → 触发 ETL
│   │   └── query/
│   │       └── query.go          # QueryUseCase: 接收问题 → RAG → 返回答案
│   │
│   ├── etl/                      # 数据清洗管道（被 usecase/ingest 调用）
│   │   ├── ingest/
│   │   │   └── loader.go         # 读取原始输入（文本/文件）
│   │   ├── transform/
│   │   │   ├── chunker.go        # 文本分块（固定长度 + 重叠）
│   │   │   └── cleaner.go        # 去噪、去重、标准化
│   │   └── load/
│   │       └── writer.go         # 写入 fragment 到存储
│   │
│   ├── rag/                      # 向量检索与 LLM 编排（被 usecase/query 调用）
│   │   ├── embed/
│   │   │   ├── embedder.go       # Embedder interface
│   │   │   └── openai_compat.go  # OpenAI 兼容 Embedding（DeepSeek endpoint）
│   │   ├── vector/
│   │   │   ├── store.go          # VectorStore interface
│   │   │   └── milvus.go         # Milvus Go SDK 实现
│   │   └── retrieval/
│   │       ├── retriever.go      # 召回 Top-K 片段
│   │       └── prompt.go         # 组装 prompt（context + question）
│   │
│   ├── api/                      # HTTP 接口适配层
│   │   ├── http/
│   │   │   ├── server.go         # chi router 注册
│   │   │   ├── ingest_handler.go # POST /v1/documents
│   │   │   └── query_handler.go  # POST /v1/query
│   │   ├── middleware/
│   │   │   ├── auth.go           # API Key 验证
│   │   │   └── logging.go        # 请求日志
│   │   └── dto/
│   │       ├── ingest.go         # IngestRequest / IngestResponse
│   │       └── query.go          # QueryRequest / QueryResponse
│   │
│   └── infra/                    # 基础设施实现（实现 domain/repository 接口）
│       ├── db/
│       │   ├── sqlite.go         # SQLite 连接与迁移（database/sql + modernc.org/sqlite）
│       │   └── document_repo.go  # DocumentRepository 实现
│       ├── vectorstore/
│       │   └── milvus_client.go  # Milvus Go SDK 封装（github.com/milvus-io/milvus-sdk-go）
│       └── llm/
│           ├── client.go         # LLMClient interface
│           └── openai_compat.go  # OpenAI 兼容实现（DeepSeek/OpenAI 切换 base_url）
│
├── pkg/                          # 可被外部复用的无业务逻辑工具
│   ├── config/
│   │   └── config.go             # 加载 YAML + 环境变量
│   ├── logger/
│   │   └── logger.go             # slog 初始化（JSON handler）
│   └── errors/
│       └── errors.go             # 统一错误码（ErrNotFound, ErrInternal...）
│
├── api/
│   └── openapi/
│       └── echosoul.yaml         # OpenAPI 3.0 接口规范
│
├── configs/
│   ├── config.yaml               # 默认配置（提交到 git）
│   └── config.local.yaml         # 本地覆盖（git-ignored）
│
├── deployments/
│   ├── Dockerfile
│   └── docker-compose.yaml       # Milvus standalone + etcd + MinIO
│
├── test/
│   └── integration/
│       ├── ingest_test.go        # 端到端 ingest 集成测试
│       └── query_test.go         # 端到端 query 集成测试
│
├── docs/
│   └── spec.md                   # 本文件
│
├── .gitignore
├── go.mod                        # module: github.com/LiXiaolong/echosoul
└── go.sum
```

---

## 分层依赖规则（Clean Architecture）

```
cmd/server
    │
    ▼
internal/api          ← HTTP 入口，调用 usecase
    │
    ▼
internal/usecase      ← 业务编排，调用 domain interface + etl + rag
    │
    ▼
internal/domain       ← 纯接口 + 实体，零依赖（最稳定）
    ▲
    │
internal/infra        ← 实现 domain/repository interface（依赖注入）
internal/etl          ← 数据管道，依赖 domain entity
internal/rag          ← 检索管道，依赖 domain entity + infra/llm
```

**硬性规则**：
- `domain` 包不能 import `infra`、`api`、`etl`、`rag`
- `usecase` 只通过 interface 调用 infra（依赖注入，非直接 import）
- `pkg/` 中的包不能 import `internal/` 中任何包

---

## Code Style

Go 标准风格 + 以下约定：

```go
// 接口命名：动词+er，放在被依赖方的包中
// internal/domain/repository/memory.go
type MemoryRepository interface {
    Save(ctx context.Context, m *entity.Memory) error
    FindByEmbedding(ctx context.Context, vec []float32, topK int) ([]*entity.Memory, error)
}

// 错误处理：在调用边界 wrap，不在内部反复 wrap
func (u *QueryUseCase) Execute(ctx context.Context, q string) (*dto.QueryResponse, error) {
    fragments, err := u.retriever.Retrieve(ctx, q)
    if err != nil {
        return nil, fmt.Errorf("retrieve fragments: %w", err)  // ✅ wrap once
    }
    // ...
}

// HTTP handler：薄层，仅做 decode/encode，业务逻辑在 usecase
func (h *QueryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    var req dto.QueryRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "invalid request", http.StatusBadRequest)
        return
    }
    resp, err := h.usecase.Execute(r.Context(), req.Question)
    // ...
}
```

**命名约定**：
- 文件名：`snake_case.go`
- 接口：`VerbNoun`（`MemoryRepository`、`TextEmbedder`）
- 实现：`Provider` 后缀（`OpenAICompatEmbedder`、`MilvusStore`）
- 错误变量：`Err` 前缀（`ErrNotFound`、`ErrInvalidInput`）

---

## Testing Strategy

| 测试类型 | 位置 | 工具 | 覆盖目标 |
|----------|------|------|----------|
| 单元测试 | `*_test.go`（与源文件同目录） | `testing` + `testify/assert` | domain entity、usecase（mock infra）、transform/chunker |
| 集成测试 | `test/integration/` | `dockertest` + 真实 Milvus/SQLite | ingest 全链路、query 全链路 |
| 契约测试 | `api/openapi/` | 未来：`oapi-codegen` 生成 | HTTP 接口契约 |

**覆盖率目标**：
- `internal/domain/` ≥ 90%
- `internal/usecase/` ≥ 80%
- `internal/etl/transform/` ≥ 85%

**Mock 策略**：usecase 层测试使用 interface mock（手写或 `mockery` 生成），**不** mock 数据库（集成测试用真实 DB）。

---

## Boundaries

**Always（每次都做）**：
- 新接口先写 interface，再写实现
- HTTP handler 不包含业务逻辑（thin handler 原则）
- 错误在调用边界 wrap 一次，使用 `%w`
- 所有配置从 `pkg/config` 读取，禁止 hardcode

**Ask First（先问再做）**：
- 新增第三方依赖（`go.mod` 变更）
- 修改 `domain/entity` 或 `domain/repository` 接口（影响全局）
- 变更 API 请求/响应结构（`dto/`）
- 更换向量库或 LLM 提供商

**Never（绝对不做）**：
- 在 `domain/` 中 import 任何外部库（除标准库）
- 在 `pkg/` 中 import `internal/` 包
- 提交包含密钥的文件（API key、token）
- 跳过失败的测试（`t.Skip` 需注明原因）

---

## Success Criteria

- [ ] `go build ./cmd/server` 零报错
- [ ] `go test ./...` 全部通过（单元测试）
- [ ] `POST /v1/documents` 能接受文本，完成 ETL → 向量写入，返回 `201`
- [ ] `POST /v1/query` 能召回相关片段并返回 LLM 生成的回答
- [ ] 未携带 API Key 的请求返回 `401`
- [ ] 服务日志为结构化 JSON，包含 `request_id`、`latency_ms`
- [ ] `docker compose up` 一键启动全部依赖

---

## Confirmed Decisions (v0.2)

> 已由用户确认，2026-04-16

| 问题 | 决策 |
|------|------|
| 向量库 | **Milvus Standalone**（Docker，Milvus Go SDK） |
| ETL 触发 | **HTTP 接口触发**（App 端上传文件 → POST /v1/documents） |
| LLM | **DeepSeek API + OpenAI 兼容接口**（同一 client，切换 base_url） |
| Go module | `github.com/LiXiaolong/echosoul` |
| 分块策略 | **512 token + 64 token 重叠**（固定大小，前期适用） |
