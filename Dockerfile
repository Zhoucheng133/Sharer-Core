# syntax=docker/dockerfile:1

# 阶段 1：构建前端（Sharer-Web 是 git submodule，构建前需要在本地初始化）
FROM oven/bun:1.2-alpine AS web
WORKDIR /src/Sharer-Web
COPY Sharer-Web/package.json Sharer-Web/bun.lockb ./
RUN bun install --frozen-lockfile
COPY Sharer-Web/ ./
RUN bunx vite build

# 阶段 2：构建 Go 服务（main.go 使用 cgo，需要 gcc）
FROM golang:1.23-alpine AS builder
RUN apk add --no-cache gcc musl-dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/Sharer-Web/dist ./Sharer-Web/dist
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o /out/sharer-core .

# 阶段 3：最终镜像
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/sharer-core /usr/local/bin/sharer-core

# 容器内固定端口，通过 docker run -p <宿主端口>:8080 映射
ENV PORT=8080
# 分享目录默认挂载点，通过 docker run -v <宿主目录>:/data 映射
ENV SHARE_DIR=/data
EXPOSE 8080
VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/sharer-core"]
