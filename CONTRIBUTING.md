---
AIGC:
  ContentProducer: '001191110102MAD55U9H0F10002'
  ContentPropagator: '001191110102MAD55U9H0F10002'
  Label: '1'
  ProduceID: 'e7fb60cf-37f3-4c1f-a45e-d681754c7763'
  PropagateID: 'e7fb60cf-37f3-4c1f-a45e-d681754c7763'
  ReservedCode1: '3d6656c2-c545-4271-8005-de665c1f3fc0'
  ReservedCode2: '3d6656c2-c545-4271-8005-de665c1f3fc0'
---

# Contributing to WireMesh

Thank you for your interest in contributing to WireMesh! This document covers the development setup, coding standards, and pull request process.

## Development Setup

### Prerequisites
- Go 1.22+
- Node.js 20+
- PostgreSQL 16+
- Redis 7+
- Docker and Docker Compose (optional, for containerized development)

### Local Development

1. **Clone the repository**
   ```bash
   git clone https://github.com/wilsonstone/wiremesh.git
   cd wiremesh
   ```

2. **Start dependencies (PostgreSQL + Redis)**
   ```bash
   docker compose -f docker-compose.dev.yml up -d postgres redis
   ```

3. **Set up environment**
   ```bash
   cp .env.example .env
   # Edit .env with local development settings
   ```

4. **Run the backend**
   ```bash
   cd control-plane
   go mod tidy
   go run cmd/server/main.go -config ../config/dev.yaml
   ```

5. **Run the frontend**
   ```bash
   cd web
   npm install
   npm run dev
   ```

6. **Run the agent (in a separate terminal)**
   ```bash
   cd agent
   go mod tidy
   go run cmd/agent/main.go -config /etc/wiremesh/agent.yaml
   ```

## Coding Standards

### Go (Backend + Agent)

1. **Follow `gofmt` and `golangci-lint`**: All code must pass `gofmt` and `go vet`.
2. **Error handling**: Always wrap errors with context using `fmt.Errorf("...: %w", err)`.
3. **SQL queries**: Always use parameterized queries. Never concatenate SQL strings.
4. **Shell commands**: Always use `exec.Command` with args. Never use shell string concatenation.
5. **File permissions**: Private key files must be `0600`. Configuration files should be `0640`.
6. **Secrets**: Never hardcode secrets, passwords, or API keys in source code. Use environment variables.
7. **Imports**: Group imports: stdlib, third-party, local. Use `goimports` for formatting.
8. **Comments**: Exported functions/types must have doc comments starting with the identifier name.
9. **Context**: All database and HTTP operations must accept and respect `context.Context`.
10. **Testing**: Write unit tests for new functionality. Run `go test -race ./...`

Example:
```go
// AllocateIPv4 allocates the next available IPv4 from the network's tunnel CIDR.
func (i *IPAM) AllocateIPv4(ctx context.Context, tenantID, networkID string) (string, error) {
    // Use parameterized queries, never string concatenation
    err := i.db.QueryRowContext(ctx,
        `SELECT tunnel_cidr_ipv4::text FROM networks WHERE id = $1 AND tenant_id = $2`,
        networkID, tenantID).Scan(&cidrStr)
    if err != nil {
        return "", fmt.Errorf("failed to get network CIDR: %w", err)
    }
    // ...
}
```

### TypeScript (Frontend)

1. **Strict mode**: All TypeScript must pass `tsc --noEmit` without errors.
2. **Components**: Use functional components with hooks. No class components.
3. **Styling**: Use Tailwind CSS utility classes. No custom CSS unless absolutely necessary.
4. **API calls**: Always handle errors gracefully. Use the centralized API client in `src/lib/api.ts`.
5. **Imports**: Use the `@/` alias for project-relative imports.
6. **Naming**: PascalCase for components, camelCase for functions/variables.

### Security Checklist for PRs

Before submitting a pull request, ensure:
- [ ] No hardcoded secrets, passwords, or API keys
- [ ] No SQL string concatenation (all queries parameterized)
- [ ] No shell string concatenation (all commands use `exec.Command` with args)
- [ ] No insecure crypto (MD5, SHA1 for passwords)
- [ ] Private key files have `0600` permissions
- [ ] Input validation on all new API endpoints
- [ ] No debug `fmt.Println` or `console.log` left in code
- [ ] Run `./scripts/security-scan.sh` and fix any errors
- [ ] New dependencies are well-maintained and necessary

## Pull Request Process

1. **Fork** the repository and create your branch from `develop`.
2. **Write tests** for your changes.
3. **Run tests**: `go test -race ./...` (backend) and `npm run build` (frontend).
4. **Run security scan**: `./scripts/security-scan.sh`
5. **Update documentation** if adding new features.
6. **Write clear commit messages** following [Conventional Commits](https://www.conventionalcommits.org/):
   ```
   feat(ipam): add IPv6 support
   fix(agent): fix heartbeat retry backoff
   docs(readme): add IPv6 section
   ```
7. **Open a pull request** with a description of changes, motivation, and testing notes.
8. **Address review feedback** promptly.

## Release Process

1. Version numbers follow [Semantic Versioning](https://semver.org/): `MAJOR.MINOR.PATCH`
2. Releases are tagged on the `main` branch.
3. A CHANGELOG.md entry is required for each release.
4. GitHub Actions CI must pass before release.

## Code of Conduct

See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md). Be respectful and constructive.

## Questions?

- Open a GitHub Discussion for questions
- Open a GitHub Issue for bugs
- Email `security@wiremesh.local` for security issues (do NOT open public issues)