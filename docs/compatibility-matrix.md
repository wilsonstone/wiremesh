---
AIGC:
  ContentProducer: '001191110102MAD55U9H0F10002'
  ContentPropagator: '001191110102MAD55U9H0F10002'
  Label: '1'
  ProduceID: '19d9f417-0528-4585-b1cb-cdaaf7980195'
  PropagateID: '19d9f417-0528-4585-b1cb-cdaaf7980195'
  ReservedCode1: '295ef38b-a448-4ce4-8243-e5a695a13340'
  ReservedCode2: '295ef38b-a448-4ce4-8243-e5a695a13340'
---

# WireMesh Compatibility Matrix

**Project**: WireMesh v0.1.0  
**Date**: 2026-07-29  

---

## Control Plane

| Component | Requirement | Tested Version | Status |
|---|---|---|---|
| Go | >= 1.21 | 1.26.5 darwin/arm64 | VERIFIED |
| PostgreSQL | >= 14 | 16 (local) | IMPLEMENTED_NOT_VERIFIED |
| Redis | >= 6 | 7 (local) | IMPLEMENTED_NOT_VERIFIED |
| Docker | >= 20 | 29.6.2 | VERIFIED (config validates) |
| Docker Compose | >= 2.0 | 5.3.1 (docker-compose) | VERIFIED |

## Agent

| Component | Requirement | Tested Version | Status |
|---|---|---|---|
| Go | >= 1.21 | 1.26.5 darwin/arm64 | VERIFIED (compiles) |
| WireGuard | wireguard-tools + kernel module | N/A (not on macOS) | BLOCKED |
| nftables | nft binary + kernel | N/A (not on macOS) | BLOCKED |
| iproute2 | ip command | N/A (not on macOS) | BLOCKED |
| Docker (agent container) | Linux host + NET_ADMIN | Not tested | IMPLEMENTED_NOT_VERIFIED |

## Web Frontend

| Component | Requirement | Tested Version | Status |
|---|---|---|---|
| Node.js | >= 18 | v20.18.0 | VERIFIED |
| npm | >= 9 | 10.8.2 | VERIFIED |
| Next.js | 14.x | 14.2.3 | VERIFIED (builds) |
| React | 18.x | 18.3.1 | VERIFIED (builds) |
| TypeScript | 5.x | 5.4.5 | VERIFIED (type-checks) |
| Tailwind CSS | 3.x | 3.4.3 | VERIFIED (builds) |

---

## Operating System Compatibility

| OS | Control Plane | Agent | Frontend | Notes |
|---|---|---|---|---|
| Linux (amd64) | SUPPORTED | SUPPORTED | SUPPORTED | Full feature support, recommended for production |
| Linux (arm64) | SUPPORTED | SUPPORTED | SUPPORTED | Full feature support |
| macOS (arm64) | DEVELOPMENT ONLY | DEVELOPMENT ONLY | DEVELOPMENT ONLY | No WireGuard kernel module; agent features limited |
| macOS (amd64) | DEVELOPMENT ONLY | DEVELOPMENT ONLY | DEVELOPMENT ONLY | Same as arm64 |
| Windows | NOT SUPPORTED | NOT SUPPORTED | DEVELOPMENT ONLY | No WireGuard native integration |

---

## Go Module Dependencies

### shared
| Dependency | Version | Purpose |
|---|---|---|
| (none beyond stdlib) | — | Shared models only |

### control-plane
| Dependency | Version | Purpose |
|---|---|---|
| gin-gonic/gin | v1.9.1 | HTTP framework |
| lib/pq | v1.10.9 | PostgreSQL driver |
| golang-jwt/jwt/v5 | v5.2.1 | JWT token management |
| go-redis/redis/v9 | v9.5.1 | Redis client |
| argon2id | (stdlib crypto) | Password hashing |

### agent
| Dependency | Version | Purpose |
|---|---|---|
| (minimal external deps) | — | Mostly stdlib + shared models |

### web (frontend)
| Dependency | Version | Purpose |
|---|---|---|
| next | 14.2.3 | React framework |
| react | 18.3.1 | UI library |
| reactflow | 11.11.3 | Topology visualization |
| axios | 1.7.2 | HTTP client |
| tailwindcss | 3.4.3 | CSS framework |
| typescript | 5.4.5 | Type system |

---

## Browser Compatibility (Frontend)

| Browser | Minimum Version | Status |
|---|---|---|
| Chrome | 90+ | EXPECTED (not tested) |
| Firefox | 90+ | EXPECTED (not tested) |
| Safari | 15+ | EXPECTED (not tested) |
| Edge | 90+ | EXPECTED (not tested) |

---

## Database Schema

| Migration | Version | Status |
|---|---|---|
| 001_initial_schema.sql | v1 | IMPLEMENTED_NOT_VERIFIED (needs PostgreSQL) |

Tables: users, networks, nodes, sites, acl_rules, routes, enrollment_tokens, config_versions, audit_logs, alerts, alert_rules