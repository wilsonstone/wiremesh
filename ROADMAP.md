---
AIGC:
  ContentProducer: '001191110102MAD55U9H0F10002'
  ContentPropagator: '001191110102MAD55U9H0F10002'
  Label: '1'
  ProduceID: '9975b610-3f22-4469-bb3f-70afddc2ec3c'
  PropagateID: '9975b610-3f22-4469-bb3f-70afddc2ec3c'
  ReservedCode1: '75447a5c-a465-41cf-99e9-51ae86bef68f'
  ReservedCode2: '75447a5c-a465-41cf-99e9-51ae86bef68f'
---

# WireMesh Roadmap

This document outlines planned features and milestones for WireMesh.

## Milestone 1: MVP (v0.1.0) - COMPLETE

**Focus**: Single-tenant Hub-Spoke and Full Mesh with basic management.

- [x] Control plane with REST API (Go/Gin)
- [x] Agent with WireGuard key management (Go)
- [x] IPAM for IPv4 allocation
- [x] Hub-Spoke and Full Mesh topology
- [x] Configuration signing and versioning
- [x] JWT + Argon2id authentication
- [x] Token-based node enrollment
- [x] Heartbeat and metrics reporting
- [x] Basic alerting (Webhook, Email, Telegram)
- [x] Web frontend (Next.js)
- [x] Docker Compose deployment
- [x] Audit logging
- [x] Security scanner
- [x] CI/CD pipeline

## Milestone 2: Multi-Tenancy & IPv6 (v0.2.0) - Q3 2026

**Focus**: Production-ready multi-tenancy and IPv6 support.

- [ ] Multi-tenant API enforcement (tenant isolation at all layers)
- [ ] Tenant admin roles and permissions (RBAC)
- [ ] IPv6 tunnel support (dual-stack WireGuard)
- [ ] IPv6 IPAM
- [ ] Config diff viewer in frontend
- [ ] WireGuard key rotation scheduling
- [ ] Rate limiting on API endpoints
- [ ] API key authentication (for automation/CI)
- [ ] Prometheus metrics exporter
- [ ] Grafana dashboard templates
- [ ] Health check endpoints with readiness probes

## Milestone 3: Advanced Networking (v0.3.0) - Q4 2026

**Focus**: Advanced routing, ACLs, and topology features.

- [ ] Partial Mesh topology with traffic optimization
- [ ] Advanced ACL (5-tuple flow rules, stateful firewall)
- [ ] Exit node / internet gateway support
- [ ] Split tunneling
- [ ] DNS management (per-network DNS servers)
- [ ] Route health checking with automatic failover
- [ ] Multi-hub support (active/active hubs)
- [ ] Relay nodes for NAT traversal fallback
- [ ] Bandwidth monitoring and quotas
- [ ] QoS/DSCP marking

## Milestone 4: Enterprise Features (v0.4.0) - Q1 2027

**Focus**: Enterprise readiness.

- [ ] SSO/SAML 2.0 integration
- [ ] OIDC integration (Google, Microsoft, Keycloak)
- [ ] LDAP/Active Directory integration
- [ ] Multi-factor authentication (TOTP)
- [ ] Role-based access control (fine-grained permissions)
- [ ] Admin API for programmatic management
- [ ] Terraform provider
- [ ] Ansible collection
- [ ] High-availability control plane (multi-instance)
- [ ] Database read replicas
- [ ] Backup and restore automation
- [ ] Configuration templates

## Milestone 5: Scale & Performance (v0.5.0) - Q2 2027

**Focus**: Scale to 1000+ nodes.

- [ ] gRPC streaming for real-time updates (replace polling)
- [ ] WebSocket-based dashboard (real-time metrics)
- [ ] Connection pooling optimization
- [ ] Horizontal scaling of control plane
- [ ] Edge agent for resource-constrained devices
- [ ] Bulk node operations
- [ ] Network segmentation (VRF-like isolation)
- [ ] Traffic mirroring for debugging
- [ ] Packet capture integration
- [ ] Performance benchmarks and load testing

## Long-Term Vision

- Mesh auto-optimization based on latency/throughput metrics
- AI-assisted anomaly detection in network metrics
- Marketplace for community-contributed ACL templates
- Mobile app for node monitoring
- Desktop client for end-user VPN access
- Kubernetes operator for cloud-native deployments
- Federation: connect multiple WireMesh instances across organizations

## Feature Requests

Feature requests are welcome! Please:
1. Check existing issues to avoid duplicates
2. Open a GitHub Discussion describing the use case
3. Upvote feature requests with a thumbs-up emoji

Features with high community demand will be prioritized in the roadmap.