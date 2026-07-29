---
AIGC:
  ContentProducer: '001191110102MAD55U9H0F10002'
  ContentPropagator: '001191110102MAD55U9H0F10002'
  Label: '1'
  ProduceID: '0150445c-514f-471f-8bde-fa0b202541ba'
  PropagateID: '0150445c-514f-471f-8bde-fa0b202541ba'
  ReservedCode1: '581b893c-66f0-4cbe-88ff-777f941b9d66'
  ReservedCode2: '581b893c-66f0-4cbe-88ff-777f941b9d66'
---

# Changelog

All notable changes to WireMesh will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Planned
- IPv6 tunnel support
- Multi-tenant isolation at API level
- SSO/SAML integration
- Node groups for topology segmentation
- Config diff viewer in frontend
- Prometheus metrics exporter
- Grafana dashboard templates

## [0.1.0] - 2026-07-29

### Added - Core Platform
- Control plane server (Go/Gin) with REST API
- PostgreSQL database schema with 20+ tables
- Redis integration for caching and task queuing
- Caddy reverse proxy with automatic TLS
- Docker Compose deployment (production and dev profiles)

### Added - Networking
- IPAM: automatic IPv4 allocation from tunnel CIDRs
- Peer orchestrator: Hub-Spoke, Full Mesh, Partial Mesh topologies
- Configuration generator with HMAC-SHA256 signing
- Configuration versioning with full history
- Route management for subnet routing
- ACL policy framework (basic match rules)

### Added - Agent (Go)
- WireGuard key generation and management (keys never leave the node)
- Configuration fetch, validation, apply, and automatic rollback
- Routing table management with IP forwarding
- nftables firewall rule management
- System metrics collection (CPU, memory, load average)
- Peer metrics via `wg show` parsing
- ICMP ping quality probes (RTT, jitter, packet loss)
- Heartbeat client with exponential backoff retry
- Enrollment via one-time tokens
- Offline resilience: runs last known config if control plane is unreachable
- Config caching for retry on network recovery

### Added - Security
- Argon2id password hashing (64MB, 3 iterations, 4 parallelism)
- JWT access tokens (30 min) and refresh tokens (24h)
- Token-based node enrollment (one-time, hashed at rest)
- Long-lived node tokens (rotatable)
- HMAC-SHA256 configuration signing
- Agent runs with minimal Linux capabilities (NET_ADMIN, NET_RAW)
- Systemd service hardening (NoNewPrivileges, ProtectSystem, etc.)
- Input validation on all API endpoints
- Audit logging for all administrative actions

### Added - Monitoring & Alerting
- Real-time dashboard (network count, node status, peer count)
- Alert engine with severity levels (critical, warning, info)
- Notification channels: Webhook, Email (SMTP), Telegram
- Alert acknowledgment workflow
- Background scheduler for heartbeat timeout detection

### Added - Web Frontend (Next.js)
- Login page with JWT authentication
- Dashboard with real-time stats and recent alerts
- Networks management (create, delete, view)
- Sites management
- Nodes management with enrollment command generation
- Node detail page (overview, metrics, config viewer)
- Routes management
- ACL policy management
- Alerts feed with acknowledge
- Audit log viewer with filtering
- Settings page (general, security, notification channels)
- Topology visualization (ReactFlow)

### Added - DevOps
- Agent install script (`scripts/install-agent.sh`) with systemd service
- Security scanner (`scripts/security-scan.sh`) for 8+ vulnerability patterns
- GitHub Actions CI/CD pipeline (build, test, security scan, Docker build, integration tests)
- Example configurations
- Comprehensive documentation (README, SECURITY, CONTRIBUTING, CODE_OF_CONDUCT, CHANGELOG, ROADMAP)

### Known Limitations (v0.1.0)
- Single-tenant only (multi-tenancy framework in place, not enforced at API level)
- IPv6 not supported in tunnels
- No SSO/SAML integration
- No Prometheus metrics exporter
- No config diff viewer in frontend (configs shown as JSON)
- ACL policies use basic match rules (no advanced flow-based ACLs)
- No automatic WireGuard key rotation schedule
- Integration tests require Docker Compose environment
- go.sum files not pre-generated (run `go mod tidy` before building)