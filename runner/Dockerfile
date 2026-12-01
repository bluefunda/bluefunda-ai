# bai-runner image (ghcr.io/bluefunda/bai-runner): bai, bai-runner, git and
# the toolchains agents build and test with. It runs on the agents node and
# polls trm-worker's cai-agents-run task queue (see cmd/bai-runner).
# Build from the repository root:
#   docker build -f runner/Dockerfile -t ghcr.io/bluefunda/bai-runner .
# CI passes GO_VERSION from go.mod; the default is for local builds.
ARG GO_VERSION=1.26.10
FROM golang:${GO_VERSION}-alpine AS builder

ARG GH_PAT
RUN apk add --no-cache git
RUN if [ -n "$GH_PAT" ]; then \
      git config --global url."https://${GH_PAT}@github.com/".insteadOf "https://github.com/"; \
    fi

WORKDIR /app
COPY go.mod go.sum ./
ENV GOPRIVATE=github.com/bluefunda/*
RUN go mod download

COPY . .

ARG VERSION=dev
RUN CGO_ENABLED=0 go build \
    -ldflags "-X github.com/bluefunda/bluefunda-ai/internal/cmd.Version=${VERSION}" \
    -o /bai ./cmd/bai && \
    CGO_ENABLED=0 go build -ldflags "-X main.Version=${VERSION}" -o /bai-runner ./cmd/bai-runner

# Runtime: the Go toolchain image, so Go repos build and test as in CI, plus
# git, Node.js and make for the rest. Add a JDK here when Android/Gradle
# repos are run (it is large, so not by default).
FROM golang:${GO_VERSION}-alpine
RUN apk add --no-cache ca-certificates git make bash nodejs npm && \
    addgroup -g 1000 runner && adduser -D -u 1000 -G runner runner && \
    mkdir -p /work && chown runner:runner /work
COPY --from=builder /bai /usr/local/bin/bai
COPY --from=builder /bai-runner /usr/local/bin/bai-runner

USER runner
ENV HOME=/home/runner WORK_DIR=/work GOFLAGS=-buildvcs=false
WORKDIR /work
ENTRYPOINT ["bai-runner"]
