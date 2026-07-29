---
AIGC:
  ContentProducer: '001191110102MAD55U9H0F10002'
  ContentPropagator: '001191110102MAD55U9H0F10002'
  Label: '1'
  ProduceID: '4095dac8-55a8-44e4-a33f-82d76b4181a8'
  PropagateID: '4095dac8-55a8-44e4-a33f-82d76b4181a8'
  ReservedCode1: '29b01a00-174a-434d-9d32-c7706af8a3e5'
  ReservedCode2: '29b01a00-174a-434d-9d32-c7706af8a3e5'
---

# WireMesh Known Issues

**Project**: WireMesh v0.1.0  
**Date**: 2026-07-29  

---

## Platform Limitations

### KI-001: WireGuard Not Available on macOS
- **Severity**: High (testing only)  
- **Impact**: WireGuard handshake, tunnel connectivity, and agent enrollment tests cannot run on macOS  
- **Workaround**: Run integration tests on Linux with WireGuard kernel module  
- **Resolution**: No code change needed — platform limitation  

### KI-002: nftables/ip Not Available on macOS  
- **Severity**: Medium (testing only)  
- **Impact**: Agent routing and firewall configuration tests cannot run on macOS  
- **Workaround**: Test on Linux with nftables installed  
- **Resolution**: No code change needed — platform limitation  

---

## Code Issues

### KI-003: Agent WireGuard Key Generation Requires `wg` Binary
- **Severity**: Low  
- **Impact**: `TestGenerateKeyPair` skips when `wg` is not in PATH  
- **Workaround**: Install `wireguard-tools` package on Linux  
- **Resolution**: Expected — key generation depends on WireGuard tooling  

### KI-004: DB-Dependent Tests Require Manual Setup
- **Severity**: Low  
- **Impact**: IPAM and orchestrator DB tests skip when `TEST_DATABASE_URL` is not set  
- **Workaround**: Set `TEST_DATABASE_URL=postgres://user:pass@localhost:5432/wiremesh_test?sslmode=disable`  
- **Resolution**: Expected — tests gracefully skip without database  

---

## Architecture Notes

### KI-005: Single Tenant Only (MVP)
- **Severity**: By design  
- **Impact**: No multi-tenancy support in v0.1.0  
- **Resolution**: Planned for Phase 2  

### KI-006: No Real-Time Topology Updates
- **Severity**: Low  
- **Impact**: Topology view requires page refresh  
- **Resolution**: WebSocket push planned for future release  

### KI-007: No Config Diff on Push
- **Severity**: Low  
- **Impact**: Full config is pushed on each change, not just the diff  
- **Resolution**: Config delta push planned for optimization  

---

## Deployment Notes

### KI-008: Docker Compose Requires Linux Host for Agent
- **Severity**: High (deployment)  
- **Impact**: Agent container needs NET_ADMIN + WireGuard kernel module, only available on Linux  
- **Workaround**: Deploy control plane + web on any Docker host; run agent only on Linux hosts  
- **Resolution**: By design — WireGuard requires kernel support  

### KI-009: No Auto-Exit-Node Configuration
- **Severity**: By design (security)  
- **Impact**: Exit node must be manually configured  
- **Resolution**: Security feature, not a bug — prevents unintended traffic routing  

---

## Dependencies

### KI-010: MD5 in object-hash (node_modules)
- **Severity**: Info  
- **Impact**: Third-party dependency uses MD5 internally; not our code  
- **Resolution**: No action needed — not a direct security risk for our use case