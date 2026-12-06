# syntax=docker/dockerfile:1
# 未实测，暂不支持。应用镜像先不做。安装用源码构建的 bin/guanka，见 docs/6_上线/安装说明.md。
# Not tested, and not supported yet. Install the bin/guanka binary; see docs/6_上线/安装说明.md.
# Build from the repository root: docker build -f deploy/Dockerfile -t guanka .

FROM node:24-bookworm-slim AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM golang:1.27-bookworm AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/ ./internal/webui/dist/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/guanka ./cmd/guanka

FROM debian:bookworm-slim
# git is needed at run time to mirror project repositories (M2).
RUN apt-get update \
  && apt-get install -y --no-install-recommends git ca-certificates \
  && rm -rf /var/lib/apt/lists/*
COPY --from=server /out/guanka /usr/local/bin/guanka
USER nobody
EXPOSE 3000
ENTRYPOINT ["guanka"]
