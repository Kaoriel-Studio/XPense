# syntax=docker/dockerfile:1

FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/xpense ./cmd/xpense

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -S xpense && adduser -S -G xpense xpense \
 && mkdir -p /data && chown xpense:xpense /data
WORKDIR /app
COPY --from=server /out/xpense /app/xpense
COPY --from=web /src/web/dist /app/web
ENV XPENSE_ADDR=:8080 \
    XPENSE_DB=/data/xpense.db \
    XPENSE_STATIC=/app/web
USER xpense
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s CMD wget -qO- http://127.0.0.1:8080/api/health || exit 1
ENTRYPOINT ["/app/xpense"]
