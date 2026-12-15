FROM node:22-alpine AS frontend-build
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

# The SQLite driver is pure Go, so the backend builds without a C toolchain.
FROM golang:1.27.5-alpine AS backend-build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend-build /src/frontend/dist ./internal/httpapi/public
RUN test -s ./internal/httpapi/public/index.html
COPY VERSION ./VERSION
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(cat VERSION)" -o /out/sun-panel ./cmd/server

FROM alpine:3.21 AS runtime
# tzdata keeps DB_TIMEZONE and MySQL loc values resolvable.
RUN apk add --no-cache ca-certificates tzdata su-exec \
    && addgroup -S -g 10001 sunpanel \
    && adduser -S -u 10001 -G sunpanel -h /app sunpanel \
    && mkdir -p /app/data /app/data/micro-apps && chown -R 10001:10001 /app
WORKDIR /app
COPY --from=backend-build --chown=10001:10001 /out/sun-panel /usr/local/bin/sun-panel
COPY --chown=0:0 deploy/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod 0755 /usr/local/bin/docker-entrypoint.sh
ENV APP_ENV=production APP_PORT=3002 DB_DRIVER=sqlite DB_SQLITE_PATH=/app/data/sun-panel-next.db MICRO_APP_STORAGE_DIR=/app/data/micro-apps
EXPOSE 3002
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:3002/api/v1/health || exit 1
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["/usr/local/bin/sun-panel"]
