FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o recipe-book ./src/main.go

FROM alpine:latest
WORKDIR /app

# yt-dlp (video audio extraction) needs ffmpeg, plus deno and the [default] extras
# to solve YouTube's JS challenges. YouTube regularly breaks old releases (HTTP 403
# on download). Bump the version to fix that: an unpinned install stays stale in the
# Docker layer cache.
ARG YT_DLP_VERSION=2026.12.12
RUN apk add --no-cache ffmpeg python3 py3-pip deno && \
    pip3 install --no-cache-dir --break-system-packages "yt-dlp[default]==${YT_DLP_VERSION}"

COPY --from=builder /app/recipe-book .
COPY src/templates ./src/templates
COPY src/static ./src/static
COPY src/db/migrations ./src/db/migrations

ENV APP_BASE_PATH=/app
ENV PORT=8080

CMD ["./recipe-book"]
