# WireMesh Evidence Collection Manifest

- Timestamp: 20260729-165155
- Collection Dir: /Volumes/MINI-2T/teleagent/wiremesh/artifacts/verification/20260729-165155
- Control Plane: http://localhost:18080

## Collected Files

| File | Size | Description |
|------|------|-------------|
| docker-ps.txt | 36 bytes | |
| ip-route-control.txt | 30 bytes | |

## Sanitization

All files have been sanitized to redact:
- WireGuard private keys
- JWT access/refresh tokens
- Node and enrollment tokens
- Password hashes and passwords
- Encryption and signing keys
- Redis passwords
- PostgreSQL passwords
- Bearer authorization headers

## Verification

To verify no secrets leaked, run:
```bash
grep -rn 'PrivateKey' /Volumes/MINI-2T/teleagent/wiremesh/artifacts/verification/20260729-165155/ | grep -v REDACTED
grep -rn 'password_hash' /Volumes/MINI-2T/teleagent/wiremesh/artifacts/verification/20260729-165155/ | grep -v REDACTED
grep -rn 'Bearer ' /Volumes/MINI-2T/teleagent/wiremesh/artifacts/verification/20260729-165155/ | grep -v REDACTED
```
