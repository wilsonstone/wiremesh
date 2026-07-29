---
AIGC:
  ContentProducer: '001191110102MAD55U9H0F10002'
  ContentPropagator: '001191110102MAD55U9H0F10002'
  Label: '1'
  ProduceID: '885bda89-40fd-4166-8d40-883eafa1fcda'
  PropagateID: '885bda89-40fd-4166-8d40-883eafa1fcda'
  ReservedCode1: '7f1bbad0-118e-4368-82a6-54e3c76d423d'
  ReservedCode2: '7f1bbad0-118e-4368-82a6-54e3c76d423d'
---

# WireMesh Security Policy

## Supported Versions

| Version | Supported          |
|---------|--------------------|
| 0.1.x   | :white_check_mark: |
| < 0.1   | :x:                |

## Security Architecture

### Private Key Management
WireMesh follows a **zero-knowledge** approach to WireGuard private keys:

1. **Key Generation**: Private keys are generated on the agent using WireGuard's built-in `wg genkey` mechanism. Keys are generated locally and never leave the node.
2. **Storage**: Private keys are stored at `/etc/wiremesh/private.key` with `0600` permissions.
3. **Transmission**: Private keys are **never** transmitted to the control plane, API, or any external service.
4. **Rotation**: Key rotation can be triggered from the control plane. The agent generates a new keypair locally and sends only the new public key to the control plane.

### Configuration Integrity
1. **Signing**: All configurations are signed with HMAC-SHA256 using a shared secret (`CONFIG_SIGNING_KEY`).
2. **Verification**: Agents verify the signature before applying any configuration. Unsigned or invalidly signed configs are rejected.
3. **Atomicity**: Configuration changes are atomic. The agent backs up the current configuration before applying a new one. If application fails, the previous configuration is automatically restored.

### Authentication
1. **User Authentication**: JWT access tokens (30 min TTL) and refresh tokens (24h TTL).
2. **Password Hashing**: Argon2id with parameters: 64MB memory, 3 iterations, 4 parallelism.
3. **Agent Authentication**: Long-lived node tokens, stored as SHA-256 hashes in the database.
4. **Enrollment**: One-time enrollment tokens, stored as SHA-256 hashes, consumed on first use.

### Network Security
1. **TLS**: All communication between agent and control plane is over TLS (Caddy provides automatic TLS).
2. **No User Traffic Forwarding**: The control plane never forwards user data. All data flows peer-to-peer over WireGuard tunnels.
3. **Agent Privileges**: The agent runs with `CAP_NET_ADMIN` and `CAP_NET_RAW` only. No `privileged: true` Docker mode.

### Input Validation
1. All API endpoints validate input using Go struct tags and explicit validation.
2. SQL queries use parameterized statements (no string concatenation).
3. Shell commands use `exec.Command` with args (no shell string concatenation).
4. UUIDs are validated before database queries.

## Security Scan

Run the included security scanner to check for common vulnerabilities:

```bash
./scripts/security-scan.sh
```

This checks for:
- Hardcoded secrets (passwords, private keys, API keys)
- Insecure command execution (shell string concatenation)
- SQL injection patterns
- Insecure cryptography (MD5, SHA1 for passwords)
- Improper file permissions on key files
- Non-example .env files
- Missing .gitignore exclusions

## Default Credentials

The system ships with a default admin user:
- Email: `admin@wiremesh.local`
- Password: `admin`

**This password MUST be changed immediately after first login.** The system displays a warning banner until the default password is changed.

## Reporting a Vulnerability

If you discover a security vulnerability in WireMesh:

1. **Do NOT** open a public GitHub issue.
2. Email: `security@wiremesh.local` (replace with your actual security contact)
3. Include:
   - Description of the vulnerability
   - Steps to reproduce
   - Potential impact
   - Suggested fix (if any)
4. You will receive an acknowledgment within 48 hours.
5. We will investigate and provide a fix timeline within 7 days.

## Security Best Practices for Deployment

1. **Change the default password** immediately after installation.
2. **Use strong JWT secrets** - at least 32 bytes of random data.
3. **Use strong database passwords** - at least 20 characters.
4. **Enable TLS** - Use Caddy's automatic TLS or provide your own certificates.
5. **Restrict API access** - Use firewall rules to limit access to the control plane API.
6. **Monitor audit logs** - Review audit logs regularly for suspicious activity.
7. **Rotate enrollment tokens** - Tokens expire, but revoke unused ones.
8. **Keep agent updated** - Update agents when new versions are released.
9. **Restrict agent capabilities** - The systemd service file limits capabilities to NET_ADMIN and NET_RAW only.
10. **Use VPN for management** - Access the control plane dashboard over a trusted network or VPN.

## Dependency Security

WireMesh uses only well-maintained, widely-used dependencies:
- `github.com/gin-gonic/gin` - HTTP framework
- `github.com/golang-jwt/jwt/v5` - JWT library
- `github.com/jackc/pgx/v5` - PostgreSQL driver
- `github.com/redis/go-redis/v9` - Redis client
- `golang.org/x/crypto` - Argon2id, crypto utilities
- `github.com/google/uuid` - UUID generation

Run `govulncheck` to scan for known vulnerabilities in dependencies:

```bash
go install golang.org/x/vuln/cmd/govulncheck@latest
cd control-plane && govulncheck ./...
cd agent && govulncheck ./...
```