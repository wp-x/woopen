# Build stage - Go backend
FROM golang:1.26-alpine3.23 AS backend-builder
WORKDIR /app
ENV GOTOOLCHAIN=auto
RUN apk add --no-cache gcc musl-dev
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o woopen ./cmd/server

# Build stage - Vue frontend (pure static output, build natively without QEMU)
FROM --platform=$BUILDPLATFORM node:22-alpine3.23 AS frontend-builder
WORKDIR /app
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Final stage
FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata su-exec && \
    addgroup -S -g 10001 woopen && \
    adduser -S -u 10001 -G woopen woopen

WORKDIR /app

# Copy backend binary and frontend dist
COPY --from=backend-builder /app/woopen ./woopen
COPY --from=frontend-builder /app/dist ./web/dist

# Prepare data directory and lightweight privilege-dropping entrypoint
RUN mkdir -p /data && \
    chown -R woopen:woopen /data && \
    printf '%s\n' \
      '#!/bin/sh' \
      'set -eu' \
      'DATA_DIR="${WOOPEN_DATA_DIR:-/data}"' \
      'if [ "$(id -u)" -eq 0 ]; then' \
      '  mkdir -p "$DATA_DIR"' \
      '  chown -R woopen:woopen "$DATA_DIR" 2>/dev/null || true' \
      '  exec su-exec woopen ./woopen "$@"' \
      'fi' \
      'exec ./woopen "$@"' \
      > /entrypoint.sh && \
    chmod 0755 /entrypoint.sh

EXPOSE 10010

ENV WOOPEN_DATA_DIR=/data
ENV WOOPEN_PORT=10010

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${WOOPEN_PORT:-10010}/api/site-config" >/dev/null || exit 1

ENTRYPOINT ["/entrypoint.sh"]
