# ============================================================
# 阶段 1：Rust 静态库编译
# ============================================================
FROM rust:1.96 AS rust-builder
WORKDIR /build
RUN apt-get update -qq && apt-get install -y -qq libc6 && rm -rf /var/lib/apt/lists/*
COPY rust_tokenizer/ rust_tokenizer/
RUN cd rust_tokenizer && cargo build --release && \
    ls -lh target/release/librust_tokenizer.a

# ============================================================
# 阶段 2：Go CGO 编译 + Rust 静态链接
# ============================================================
FROM golang:1.26-bookworm AS go-builder
WORKDIR /build

RUN apt-get update -qq && apt-get install -y -qq gcc && rm -rf /var/lib/apt/lists/*

COPY --from=rust-builder /build/rust_tokenizer/target/release/librust_tokenizer.a \
     rust_tokenizer/target/release/librust_tokenizer.a

COPY go.mod go.sum ./
RUN GOPROXY=https://goproxy.cn,direct go mod download

COPY cmd/ cmd/
COPY internal/ internal/

RUN CGO_ENABLED=1 GOOS=linux CC=gcc \
    go build -ldflags="-s -w" \
    -o server \
    ./cmd/server/

RUN ls -lh server

# ============================================================
# 阶段 3：前端构建
# ============================================================
FROM node:22-slim AS frontend-builder
WORKDIR /build
COPY frontend/package.json ./
RUN npm install
COPY frontend/ ./
RUN npx vite build && ls -lh dist/

# ============================================================
# 阶段 4：运行时
# ============================================================
FROM debian:bookworm-slim AS runtime
RUN apt-get update -qq && apt-get install -y -qq ca-certificates wget && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=go-builder /build/server .
COPY --from=frontend-builder /build/dist/ frontend/

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

ENTRYPOINT ["./server"]
