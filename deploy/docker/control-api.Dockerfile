# ============================================================
# Control Plane API Dockerfile
# Multi-stage build for minimal image
# ============================================================

# ---- Dev stage (for docker-compose.dev.yml) ----
FROM golang:1.22-alpine AS dev
RUN go install github.com/air-verse/air@latest
WORKDIR /app
COPY control-plane/go.mod control-plane/go.sum ./control-plane/
COPY shared/go.mod shared/go.sum ./shared/
RUN go mod download
WORKDIR /app/control-plane
CMD ["air"]

# ---- Builder stage ----
FROM golang:1.22-alpine AS builder
RUN apk add --no-cache git ca-certificates

WORKDIR /app

# Copy shared module
COPY shared/go.mod shared/go.sum ./shared/

# Copy control-plane module
COPY control-plane/go.mod control-plane/go.sum ./control-plane/

# Download dependencies
WORKDIR /app/control-plane
RUN go mod download

# Copy source
WORKDIR /app
COPY shared/ ./shared/
COPY control-plane/ ./control-plane/

# Build
WORKDIR /app/control-plane
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /wiremesh-server ./cmd/server

# ---- Runtime stage ----
FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata wget && \
    adduser -D -h /var/lib/wiremesh wiremesh

COPY --from=builder /wiremesh-server /app/wiremesh-server

USER wiremesh
WORKDIR /var/lib/wiremesh

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/wiremesh-server"]
CMD ["serve"]
