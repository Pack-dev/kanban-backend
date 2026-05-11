# syntax=docker/dockerfile:1.7

# --- build stage ---
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags='-s -w' -trimpath -o /out/server ./cmd/server

# --- runtime stage ---
# alpine (not distroless) so busybox wget is available for the docker-compose
# healthcheck. Storage is external Postgres; the container itself is stateless.
FROM alpine:3.20 AS runtime
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S app \
 && adduser -S -G app app

WORKDIR /app
COPY --from=build /out/server /app/server

ENV PORT=8080 \
    CORS_ORIGIN=http://localhost:8080

USER app
EXPOSE 8080
ENTRYPOINT ["/app/server"]
