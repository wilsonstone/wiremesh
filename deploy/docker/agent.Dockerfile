# ============================================================
# Node Agent Dockerfile
# Multi-stage build for minimal image
# Requires NET_ADMIN capability for WireGuard management
# ============================================================

# ---- Builder stage ----
FROM golang:1.22-alpine AS builder
RUN apk add --no-cache git

WORKDIR /app

# Copy shared module
COPY shared/go.mod shared/go.sum ./shared/

# Copy agent module
COPY agent/go.mod agent/go.sum ./agent/

WORKDIR /app/agent
RUN go mod download

# Copy source
WORKDIR /app
COPY shared/ ./shared/
COPY agent/ ./agent/

# Build
WORKDIR /app/agent
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /wiremesh-agent ./cmd/agent

# ---- Runtime stage ----
FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata wireguard-tools iptables nftables iproute2 && \
    adduser -D -h /var/lib/wiremesh-agent wiremesh

COPY --from=builder /wiremesh-agent /usr/local/bin/wiremesh-agent

# Agent needs root for network operations
# In Docker, run with: --cap-add=NET_ADMIN
USER root
WORKDIR /var/lib/wiremesh-agent

ENTRYPOINT ["wiremesh-agent"]
