# Go+Rust 混合架构 AI Agent 编排服务

基于 Go+Rust 混合架构的 AI Agent 编排服务，支持 ReAct 推理循环、多工具调用、Docker 沙箱代码执行和 Rust 高性能 Token 计数。

## 技术栈

| 组件 | 技术 |
|:---|:---|
| HTTP 框架 | Go 1.26 + Gin |
| Agent 编排 | ReAct 循环（Plan → Execute → Observe） |
| 多模型调用 | DeepSeek API（OpenAI 兼容 function calling） |
| 高性能计算 | Rust 1.96 + tiktoken-rs（cl100k_base） |
| 跨语言桥接 | CGO 静态链接（Linux/Windows 双平台） |
| 代码沙箱 | Docker 容器隔离执行（Python） |
| 前端 | 原生 HTML + CSS + JavaScript（深色主题） |
| 部署 | 多阶段 Docker 构建（Rust → Go CGO → 前端 → 运行时） |

## 核心特性

- **ReAct Agent** — Plan → Execute → Observe 推理循环，最多 5 轮迭代
- **Calculator 工具** — 递归下降表达式解析器，安全计算 + - * / ()
- **Code Executor 工具** — Docker 沙箱隔离，网络禁用，128MB 内存限制，10s 超时
- **Rust Token 计数** — cl100k_base 分词器，CGO 静态链接，P99 < 1ms
- **多轮会话记忆** — 自动消息修复 + 历史压缩，保持干净对话流
- **前端控制台** — 执行链路卡片展示、工具调用标签、性能指标面板
- **Docker 一键部署** — 四阶段构建，117MB 最终镜像

## 项目结构

```
agent-service/
├── cmd/server/
│   ├── main.go                      # Gin HTTP 服务入口（6 个路由）
│   ├── cgo_bridge_linux.go          # CGO 桥接（Linux）
│   ├── cgo_bridge_windows.go        # CGO 桥接（Windows）
│   └── cgo_bridge_fallback.go       # 非 CGO 回退
├── internal/agent/
│   ├── agent.go                     # ReAct Agent 核心
│   ├── model_manager.go             # DeepSeek API 调用
│   ├── tool_registry.go             # 工具注册表（Calculator + CodeExecutor）
│   └── types.go                     # 共享类型定义
├── rust_tokenizer/
│   ├── Cargo.toml
│   ├── src/lib.rs                   # C ABI 导出 token_count()
│   └── src/bin/token_count.rs       # 独立二进制（回退用）
├── frontend/
│   ├── src/index.html               # 聊天界面
│   ├── src/style.css                # 深色主题
│   ├── src/app.js                   # 前端逻辑
│   └── src-tauri/                   # Tauri 桌面应用骨架
├── Dockerfile                       # 多阶段构建
├── docker-build.ps1                 # Windows 构建脚本
├── docker-run.ps1                   # Windows 运行脚本
├── benchmark.txt                    # 压测报告
└── PROJECT_REPORT.md                # 完成度评估
```

## 快速启动

### 1. 配置 API Key

```bash
# Linux / Mac
export DEEPSEEK_API_KEY="sk-你的Key"

# Windows CMD
set DEEPSEEK_API_KEY=sk-你的Key

# Windows PowerShell
$env:DEEPSEEK_API_KEY="sk-你的Key"
```

### 2. 直接运行（开发模式）

```bash
cd agent-service
go run ./cmd/server/
```

服务启动后访问：

| URL | 说明 |
|:---|:---|
| `http://localhost:8080/health` | 健康检查 |
| `http://localhost:8080/chat` | 聊天 API（POST JSON） |
| `http://localhost:8080/status` | 系统状态 |
| `http://localhost:8080/metrics` | 性能指标 |
| `http://localhost:8080/models` | 模型列表 |

前端开发服务器：

```bash
cd frontend
npm install
npx vite
# 浏览器打开 http://localhost:1420
```

### 3. Docker 运行（生产模式）

```bash
docker build -t agent-service .
docker run -p 8080:8080 -e DEEPSEEK_API_KEY=$DEEPSEEK_API_KEY agent-service
```

浏览器打开 `http://localhost:8080` 即可使用完整前端界面。

## API 说明

### POST /chat

```bash
curl -X POST http://localhost:8080/chat \
  -H "Content-Type: application/json; charset=utf-8" \
  -d '{"message":"计算 123*456+789"}'
```

响应：

```json
{
  "reply": "123*456+789 = 56877",
  "steps": [
    {
      "thought": "用户要求计算 123*456+789",
      "action": "calculator({\"expression\":\"123*456+789\"})",
      "result": "123*456+789 = 56877"
    }
  ],
  "token_count": 45,
  "total_tokens": 156
}
```

## CGO 编译（可选）

### Linux（Docker 内）

```bash
docker run --rm -v "$(pwd):/app" -w /app/rust_tokenizer rust:1.96 cargo build --release
docker run --rm -v "$(pwd):/app" -w /app golang:1.26 bash -c \
  "apt update && apt install -y gcc && CGO_ENABLED=1 GOPROXY=https://goproxy.cn,direct go build -o server_cgo ./cmd/server/"
```

### Windows（需要 MSYS2 MinGW-w64）

```bash
# 1. 安装 GNU 工具链
rustup target add x86_64-pc-windows-gnu

# 2. 编译 Rust 静态库
cd rust_tokenizer
cargo build --release --target x86_64-pc-windows-gnu

# 3. CGO 编译
cd ..
CGO_ENABLED=1 go build -o server_cgo.exe ./cmd/server/
```

## 工具说明

### Calculator

- 支持 `+` `-` `*` `/` `()` 运算
- 表达式长度 ≤ 100 字符
- 递归下降解析，安全无 eval

### Code Executor（需要 Docker）

- Docker 容器隔离（`python:3.11-slim`）
- 网络完全隔离（`--network none`）
- 内存限制 128MB
- 超时 10 秒
- 危险关键词检测

## 性能基准

| 指标 | 数值 |
|:---|:---|
| 成功率 (100 请求) | 100% |
| 10 并发稳定性 | 0 错误 |
| Token 计数 P99 | < 0.01ms |
| 二进制大小（CGO 模式） | 31MB（Go）+ 28MB（Rust 静态库） |

## License

MIT
