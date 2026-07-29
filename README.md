---
AIGC:
  ContentProducer: '001191110102MAD55U9H0F10002'
  ContentPropagator: '001191110102MAD55U9H0F10002'
  Label: '1'
  ProduceID: 'e5dbe13e-a822-4c05-a138-9ada976e00ba'
  PropagateID: 'e5dbe13e-a822-4c05-a138-9ada976e00ba'
  ReservedCode1: '980f8e3f-6143-43e4-80f0-210452ae7644'
  ReservedCode2: '980f8e3f-6143-43e4-80f0-210452ae7644'
---

# WireMesh

**Lightweight SD-WAN Management Platform Built on WireGuard**

WireMesh is an open-source, self-hosted enterprise networking platform that simplifies the deployment and management of WireGuard-based VPN networks. It provides a centralized control plane for orchestrating Hub-Spoke, Full Mesh, and Partial Mesh topologies without exposing your private keys.

## Key Features

### Core Networking
- **Hub-Spoke, Full Mesh, Partial Mesh** topology support
- **IPAM** - Automatic IPv4 address allocation from tunnel CIDRs
- **Route management** - Subnet routing for site-to-site connectivity
- **Multi-network** - Manage multiple isolated VPN networks per tenant
- **Config signing** - All WireGuard configs are HMAC-signed and verified by agents

### Security
- **Private keys never leave the node** - Agent generates WireGuard key pairs locally
- **Argon2id password hashing** for user authentication
- **JWT** access/refresh token authentication
- **Token-based node enrollment** - One-time enrollment tokens, hashed at rest
- **Signed configurations** - HMAC-SHA256 signatures prevent tampering
- **Input validation** on all API endpoints
- **Audit logging** for all administrative actions

### Operations
- **Real-time monitoring** - CPU, memory, load average, network traffic
- **Peer quality probes** - ICMP ping-based RTT, jitter, packet loss
- **Alerting** - Webhook, Email, Telegram notification channels
- **Config versioning** - Full history of config changes with rollback
- **Multi-tenancy** - Tenant isolation at the data layer (MVP: single tenant)

### Agent
- **Zero-touch enrollment** - Single command installation via enrollment token
- **Offline resilience** - Agent continues running last known config if control plane is unreachable
- **Automatic rollback** - Failed config changes roll back to previous working state
- **Privilege dropping** - Agent runs with minimal capabilities (NET_ADMIN only)

## Architecture

```
                                  +------------------+
                                  |   Web Frontend   |
                                  | (Next.js + TS)   |
                                  +--------+---------+
                                           |
                                  +--------+---------+
                                  |  Caddy (TLS)     |
                                  +--------+---------+
                                           |
                  +------------------------+------------------------+
                  |                        |                        |
          +-------+-------+       +--------+--------+       +-------+-------+
          | Control Plane |       |     Redis       |       |  PostgreSQL   |
          |   (Go/Gin)    |       | (cache/queue)   |       |   (data)      |
          +-------+-------+       +-----------------+       +---------------+
                  |
         +--------+--------+
         |                 |
  +------+-------+  +------+-------+
  |  Agent (Hub) |  | Agent (Spoke)|
  |   (Go)       |  |    (Go)      |
  +--------------+  +--------------+
         |                 |
         +---- WireGuard ---+
              (P2P tunnel)
```

The control plane **never forwards user traffic**. It only orchestrates configuration. Data flows directly between nodes over WireGuard tunnels.

## Quick Start

### Prerequisites
- Docker and Docker Compose
- Linux server with public IP (for control plane)
- UDP port 51820 open on agent nodes

### 1. Clone and Configure

```bash
git clone https://github.com/wiremesh/wiremesh.git
cd wiremesh
cp .env.example .env
# Edit .env with your settings (especially JWT_SECRET and passwords)
```

### 2. Start the Platform

```bash
docker compose up -d
```

### 3. Access the Dashboard

Open `https://localhost:8443` in your browser.

Default credentials:
- Email: `admin@wiremesh.local`
- Password: `admin`

**Change the default password immediately after first login.**

### 4. Create a Network

1. Go to **Networks** → **Add Network**
2. Set name, tunnel CIDR (e.g., `10.0.0.0/24`), and topology mode
3. Save

### 5. Enroll a Node

1. Go to **Nodes** → **Add Node**
2. Fill in node name and select the network
3. Click the **key icon** to generate an enrollment command
4. Run the command on your target server:

```bash
curl -fsSL https://your-server:8443/install-agent.sh | \
  sudo bash -s -- --token <enrollment-token> --server https://your-server:8443
```

The agent will auto-enroll, generate its WireGuard keys locally, and establish the tunnel.

## Tech Stack

| Component     | Technology                          |
|---------------|-------------------------------------|
| Backend       | Go 1.22, Gin, PostgreSQL, Redis    |
| Agent         | Go 1.22, WireGuard userspace       |
| Frontend      | Next.js 14, TypeScript, Tailwind    |
| Deployment    | Docker Compose, Caddy (TLS)         |
| Auth          | JWT, Argon2id                       |
| Config        | YAML, HMAC-SHA256 signing           |

## Project Structure

```
wiremesh/
├── control-plane/          # Go backend (API server)
│   ├── cmd/server/         # Entry point
│   ├── internal/           # Internal packages
│   │   ├── agentapi/       # Agent-facing API
│   │   ├── alerts/         # Alert engine
│   │   ├── auth/           # JWT + password hashing
│   │   ├── config/         # App configuration
│   │   ├── db/             # Database + migrations
│   │   ├── handlers/       # HTTP handlers
│   │   ├── ipam/           # IP address management
│   │   ├── middleware/     # Auth, CORS middleware
│   │   ├── orchestrator/   # Peer orchestration + config gen
│   │   ├── scheduler/      # Background tasks
│   │   └── security/       # Crypto: AES, HMAC, tokens
│   └── migrations/         # SQL migrations
├── agent/                  # Go agent (runs on nodes)
│   ├── cmd/agent/          # Entry point
│   └── internal/           # Internal packages
│       ├── config/         # Agent configuration
│       ├── heartbeat/      # Heartbeat client
│       ├── metrics/        # System + peer metrics
│       ├── nftables/       # Firewall rules
│       ├── registrar/      # Enrollment
│       ├── routing/        # Route management
│       ├── store/          # Config client + caching
│       └── wireguard/      # Key management + WG config
├── shared/                 # Shared Go models
├── web/                    # Next.js frontend
│   └── src/
│       ├── app/            # Pages (App Router)
│       ├── components/     # React components
│       └── lib/            # API client
├── deploy/                 # Docker, Caddy configs
├── scripts/                # Install, security scan
├── examples/               # Example configs
└── docs/                   # Documentation
```

## Security Model

### Private Key Security
- WireGuard private keys are generated **on the agent** and **never transmitted** to the control plane
- The control plane only stores public keys
- Agent private key files are stored with `0600` permissions
- Key rotation is supported via authenticated API call

### Configuration Integrity
- Every WireGuard config is signed with HMAC-SHA256 using a shared secret
- Agents verify the signature before applying any configuration
- Failed configuration changes trigger automatic rollback to the previous working state
- Configuration changes are atomic with version tracking

### Authentication
- User auth: JWT access tokens (30min) + refresh tokens (24h)
- Password hashing: Argon2id (64MB memory, 3 iterations, 4 parallelism)
- Agent auth: Long-lived node tokens, rotated on demand
- Enrollment: One-time tokens, hashed at rest with SHA-256

See [SECURITY.md](SECURITY.md) for full security documentation and vulnerability reporting.

## Integration Tests

The project includes integration tests with Docker Compose:

```bash
# Run 3-node test cluster
docker compose -f docker-compose.dev.yml --profile test up -d

# Run Go tests
cd control-plane && go test -tags=integration ./tests/...
```

## Development

```bash
# Start development environment (PostgreSQL + Redis)
docker compose -f docker-compose.dev.yml up -d postgres redis

# Copy dev config
cp config/dev.env config/dev.local.env
# Edit config/dev.local.env with your local settings

# Run backend in dev mode
source config/dev.local.env
cd control-plane && go mod tidy && go run cmd/server/main.go

# Run frontend in dev mode (separate terminal)
cd web && npm install && npm run dev

# Run security scan
./scripts/security-scan.sh
```

## Roadmap

See [ROADMAP.md](ROADMAP.md) for planned features and milestones.

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup and contribution guidelines.

## Acknowledgments

- [WireGuard](https://www.wireguard.com/) by Jason A. Donenfeld
- [Gin](https://gin-gonic.com/) web framework
- [Next.js](https://nextjs.org/) by Vercel
- All open-source dependencies listed in go.mod and package.json