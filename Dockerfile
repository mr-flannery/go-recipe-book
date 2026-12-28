FROM node:24-alpine3.25@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS assets
WORKDIR /app/src/frontend
COPY src/frontend/ ./
RUN npm ci --ignore-scripts && node copy-assets.mjs

FROM golang:1.27-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o recipe-book ./src/main.go

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
WORKDIR /app

# yt-dlp (video audio extraction) needs ffmpeg, plus deno and the [default] extras
# to solve YouTube's JS challenges. YouTube regularly breaks old releases (HTTP 403
# on download). Dependabot updates it; see the README for updating it sooner.
COPY yt-dlp/requirements.txt /tmp/requirements.txt
RUN apk add --no-cache ffmpeg python3 py3-pip deno && \
    pip3 install --no-cache-dir --break-system-packages --require-hashes -r /tmp/requirements.txt && \
    yt-dlp --version

COPY --from=builder /app/recipe-book .
COPY src/templates ./src/templates
COPY src/static ./src/static
COPY --from=assets /app/src/static/npm ./src/static/npm
COPY src/db/migrations ./src/db/migrations

ENV APP_BASE_PATH=/app
ENV PORT=8080

# yt-dlp and deno cache files in the home directory.
RUN adduser -D -u 10001 app
USER app

CMD ["./recipe-book"]
