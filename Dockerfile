# syntax=docker/dockerfile:1.7

# --- build stage ---
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Static binary; modernc.org/sqlite is pure Go so CGO is off.
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags='-s -w' -trimpath -o /out/server ./cmd/server

# --- runtime stage ---
# alpine (not distroless) so the SQLite write directory can be chown'd and the
# image has busybox wget for the docker-compose healthcheck.
FROM alpine:3.20 AS runtime
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S app \
 && adduser -S -G app -h /app app \
 && mkdir -p /data \
 && chown -R app:app /data

WORKDIR /app
COPY --from=build /out/server /app/server

ENV PORT=8080 \
    DB_PATH=/data/app.db \
    CORS_ORIGIN=http://localhost:8080

USER app
EXPOSE 8080
ENTRYPOINT ["/app/server"]
