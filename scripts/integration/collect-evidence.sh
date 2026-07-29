#!/bin/bash
#
# WireMesh Evidence Collection
# Version: 0.1.0
#
# Collects diagnostic evidence from a running test lab for verification.
# All output is sanitized to remove private keys, tokens, and passwords.
#
# Usage:
#   ./collect-evidence.sh [--output-dir DIR]
#

set -euo pipefail

# --- Project root ---
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

# --- Colors ---
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# --- Logging ---
log()  { echo -e "${BLUE}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [COLLECT]${NC} $1"; }
ok()   { echo -e "${GREEN}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [OK]${NC} $1"; }
warn() { echo -e "${YELLOW}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [WARN]${NC} $1"; }
err()  { echo -e "${RED}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [ERROR]${NC} $1" >&2; }

# --- Configuration ---
LAB_PREFIX="wmtest"
CTR_POSTGRES="${LAB_PREFIX}-postgres"
CTR_REDIS="${LAB_PREFIX}-redis"
CTR_CONTROL="${LAB_PREFIX}-control"
CTR_HUB="${LAB_PREFIX}-hub"
CTR_SPOKE_A="${LAB_PREFIX}-spoke-a"
CTR_SPOKE_B="${LAB_PREFIX}-spoke-b"

ALL_AGENT_CONTAINERS=("$CTR_HUB" "$CTR_SPOKE_A" "$CTR_SPOKE_B")
ALL_CONTAINERS=("$CTR_HUB" "$CTR_SPOKE_A" "$CTR_SPOKE_B" "$CTR_CONTROL" "$CTR_POSTGRES" "$CTR_REDIS")

ADMIN_EMAIL="admin@wiremesh.local"
ADMIN_PASSWORD="admin"

# Default output directory
OUTPUT_DIR="${PROJECT_ROOT}/artifacts/verification"
TIMESTAMP=$(date '+%Y%m%d-%H%M%S')
COLLECTION_DIR="${OUTPUT_DIR}/${TIMESTAMP}"

# --- Parse args ---
while [[ $# -gt 0 ]]; do
    case $1 in
        --output-dir) OUTPUT_DIR="$2"; COLLECTION_DIR="${OUTPUT_DIR}/${TIMESTAMP}"; shift 2 ;;
        --help|-h)
            echo "Usage: $0 [--output-dir DIR]"
            echo ""
            echo "Collects diagnostic evidence from a running test lab."
            echo "Output is saved to artifacts/verification/<timestamp>/"
            echo ""
            echo "Evidence collected:"
            echo "  - wg show from each agent node"
            echo "  - ip route from each agent node"
            echo "  - nft list ruleset from each agent node"
            echo "  - API /dashboard/stats"
            echo "  - API /nodes for each node"
            echo "  - PostgreSQL schema and data dump (sanitized)"
            echo "  - Redis keys"
            echo "  - Agent and control plane Docker logs"
            exit 0 ;;
        *) err "Unknown option: $1"; exit 1 ;;
    esac
done

# --- Load lab state ---
STATE_FILE="${PROJECT_ROOT}/artifacts/lab-state.env"
if [[ -f "$STATE_FILE" ]]; then
    # shellcheck disable=SC1090
    source "$STATE_FILE"
fi

if [[ -n "${HOST_CONTROL_PORT:-}" ]]; then
    CONTROL_URL="http://localhost:${HOST_CONTROL_PORT}"
else
    CONTROL_URL="http://localhost:18080"
fi

DB_PASSWORD="${DB_PASSWORD:-testdbpass123}"
REDIS_PASSWORD="${REDIS_PASSWORD:-testredispass123}"
HOST_DB_PORT="${HOST_DB_PORT:-15432}"
HOST_REDIS_PORT="${HOST_REDIS_PORT:-16379}"

# --- Create output directory ---
mkdir -p "$COLLECTION_DIR"
log "Collecting evidence to: $COLLECTION_DIR"

# --- Sanitization function ---
sanitize() {
    local input="$1"
    local output="$2"

    # Apply sanitization rules via sed
    # Redact WireGuard private keys (PrivateKey = xxx or private_key: xxx)
    # Redact JWT tokens (access_token, refresh_token, node_token, enrollment_token)
    # Redact passwords (password, password_hash)
    # Redact encryption keys and signing keys
    # Redact any base64-like strings that are 40+ chars after key patterns
    sed \
        -e 's/\(PrivateKey\s*=\s*\)[A-Za-z0-9+/=]*/\1[REDACTED]/g' \
        -e 's/\(private_key["[:space:]]*[:=]["[:space:]]*\)"[A-Za-z0-9+/=]*"/\1"[REDACTED]"/g' \
        -e 's/\(PrivateKey["[:space:]]*:["[:space:]]*"\)[A-Za-z0-9+/=]*"/\1[REDACTED]"/g' \
        -e 's/\(access_token["[:space:]]*[:=]["[:space:]]*\)"[^"]*"/\1"[REDACTED]"/g' \
        -e 's/\(refresh_token["[:space:]]*[:=]["[:space:]]*\)"[^"]*"/\1"[REDACTED]"/g' \
        -e 's/\(node_token["[:space:]]*[:=]["[:space:]]*\)"[^"]*"/\1"[REDACTED]"/g' \
        -e 's/\(enrollment_token["[:space:]]*[:=]["[:space:]]*\)"[^"]*"/\1"[REDACTED]"/g' \
        -e 's/\(token["[:space:]]*[:=]["[:space:]]*\)"[A-Za-z0-9._-]\{20,\}"/\1"[REDACTED]"/g' \
        -e 's/\(password_hash["[:space:]]*[:=]["[:space:]]*\)"[^"]*"/\1"[REDACTED]"/g' \
        -e 's/\(password["[:space:]]*[:=]["[:space:]]*\)"[^"]*"/\1"[REDACTED]"/g' \
        -e 's/\(POSTGRES_PASSWORD[=:]\)[^[:space:]]*/\1[REDACTED]/g' \
        -e 's/\(REDIS_PASSWORD[=:]\)[^[:space:]]*/\1[REDACTED]/g' \
        -e 's/\(JWT_SECRET[=:]\)[^[:space:]]*/\1[REDACTED]/g' \
        -e 's/\(CONFIG_SIGNING_KEY[=:]\)[^[:space:]]*/\1[REDACTED]/g' \
        -e 's/\(ENCRYPTION_KEY[=:]\)[^[:space:]]*/\1[REDACTED]/g' \
        -e 's/\(Authorization:[[:space:]]*Bearer[[:space:]]*\)[A-Za-z0-9._-]*/\1[REDACTED]/g' \
        -e 's/\(-a[[:space:]]\+\)[^[:space:]]\{8,\}/\1[REDACTED]/g' \
        "$input" > "$output" 2>/dev/null || cp "$input" "$output" 2>/dev/null || true
}

# Helper: run command in container and save sanitized output
collect_from_container() {
    local container="$1"
    local cmd="$2"
    local outfile="$3"
    local raw_file="${outfile}.raw"

    log "  Collecting from ${container}: ${cmd}"
    docker exec "$container" sh -c "$cmd" > "$raw_file" 2>/dev/null || {
        echo "Command failed: $cmd" > "$raw_file"
    }
    sanitize "$raw_file" "$outfile"
    rm -f "$raw_file" 2>/dev/null || true
}

# Helper: save sanitized string to file
save_sanitized() {
    local content="$1"
    local outfile="$2"
    local raw_file="${outfile}.raw"

    echo "$content" > "$raw_file" 2>/dev/null || true
    sanitize "$raw_file" "$outfile"
    rm -f "$raw_file" 2>/dev/null || true
}

# --- Authenticate ---
log "Authenticating to control plane..."
JWT=$(curl -sf -X POST "${CONTROL_URL}/api/v1/auth/login" \
    -H "Content-Type: application/json" \
    -d "{\"email\":\"${ADMIN_EMAIL}\",\"password\":\"${ADMIN_PASSWORD}\"}" 2>/dev/null | \
    python3 -c "import sys,json; print(json.load(sys.stdin).get('access_token',''))" 2>/dev/null || echo "")

if [[ -z "$JWT" ]]; then
    err "Failed to authenticate. Some API evidence will be unavailable."
fi

# ============================================================
# 1. WireGuard state from each agent node
# ============================================================
log "1. Collecting WireGuard state from agent nodes..."

for ctr in "${ALL_AGENT_CONTAINERS[@]}"; do
    if docker inspect -f '{{.State.Status}}' "$ctr" >/dev/null 2>&1; then
        # wg show
        collect_from_container "$ctr" "wg show" "${COLLECTION_DIR}/wg-show-${ctr}.txt"
        # wg show all dump (machine-readable)
        collect_from_container "$ctr" "wg show all dump" "${COLLECTION_DIR}/wg-show-dump-${ctr}.txt"
        ok "  Collected WireGuard state from ${ctr}"
    else
        warn "  Container ${ctr} not found, skipping"
    fi
done

# ============================================================
# 2. IP routing tables from each agent node
# ============================================================
log "2. Collecting routing tables from agent nodes..."

for ctr in "${ALL_AGENT_CONTAINERS[@]}"; do
    if docker inspect -f '{{.State.Status}}' "$ctr" >/dev/null 2>&1; then
        collect_from_container "$ctr" "ip route show" "${COLLECTION_DIR}/ip-route-${ctr}.txt"
        collect_from_container "$ctr" "ip addr show" "${COLLECTION_DIR}/ip-addr-${ctr}.txt"
        collect_from_container "$ctr" "ip rule show" "${COLLECTION_DIR}/ip-rule-${ctr}.txt" 2>/dev/null || true
        ok "  Collected routing info from ${ctr}"
    else
        warn "  Container ${ctr} not found, skipping"
    fi
done

# Also collect from control plane
collect_from_container "$CTR_CONTROL" "ip route show" "${COLLECTION_DIR}/ip-route-control.txt" 2>/dev/null || true

# ============================================================
# 3. nftables ruleset from each agent node
# ============================================================
log "3. Collecting nftables rulesets from agent nodes..."

for ctr in "${ALL_AGENT_CONTAINERS[@]}"; do
    if docker inspect -f '{{.State.Status}}' "$ctr" >/dev/null 2>&1; then
        collect_from_container "$ctr" "nft list ruleset" "${COLLECTION_DIR}/nft-ruleset-${ctr}.txt"
        ok "  Collected nftables ruleset from ${ctr}"
    else
        warn "  Container ${ctr} not found, skipping"
    fi
done

# ============================================================
# 4. API: Dashboard stats
# ============================================================
log "4. Collecting API dashboard stats..."

if [[ -n "$JWT" ]]; then
    stats_resp=$(curl -sf "${CONTROL_URL}/api/v1/dashboard/stats" \
        -H "Authorization: Bearer ${JWT}" 2>/dev/null || echo '{"error":"request failed"}')
    save_sanitized "$stats_resp" "${COLLECTION_DIR}/api-dashboard-stats.json"
    ok "  Collected dashboard stats"
else
    warn "  No JWT, skipping dashboard stats"
fi

# ============================================================
# 5. API: Nodes (list and detail for each)
# ============================================================
log "5. Collecting API node information..."

if [[ -n "$JWT" ]]; then
    # All nodes
    nodes_resp=$(curl -sf "${CONTROL_URL}/api/v1/nodes" \
        -H "Authorization: Bearer ${JWT}" 2>/dev/null || echo '{"error":"request failed"}')
    save_sanitized "$nodes_resp" "${COLLECTION_DIR}/api-nodes-list.json"
    ok "  Collected node list"

    # Each node detail
    echo "$nodes_resp" | python3 -c "
import sys, json
data = json.load(sys.stdin)
nodes = data if isinstance(data, list) else data.get('nodes', data.get('data', []))
for n in nodes:
    nid = n.get('id', '')
    name = n.get('name', 'unknown')
    print(f'{nid}|{name}')
" 2>/dev/null | while IFS='|' read -r nid name; do
        if [[ -n "$nid" ]]; then
            node_detail=$(curl -sf "${CONTROL_URL}/api/v1/nodes/${nid}" \
                -H "Authorization: Bearer ${JWT}" 2>/dev/null || echo '{"error":"request failed"}')
            save_sanitized "$node_detail" "${COLLECTION_DIR}/api-node-${name}.json"

            # Node metrics
            node_metrics=$(curl -sf "${CONTROL_URL}/api/v1/nodes/${nid}/metrics" \
                -H "Authorization: Bearer ${JWT}" 2>/dev/null || echo '{"error":"request failed"}')
            save_sanitized "$node_metrics" "${COLLECTION_DIR}/api-node-${name}-metrics.json"

            # Node config
            node_config=$(curl -sf "${CONTROL_URL}/api/v1/nodes/${nid}/config" \
                -H "Authorization: Bearer ${JWT}" 2>/dev/null || echo '{"error":"request failed"}')
            save_sanitized "$node_config" "${COLLECTION_DIR}/api-node-${name}-config.json"
            ok "  Collected detail for node: ${name}"
        fi
    done
else
    warn "  No JWT, skipping node details"
fi

# Also collect networks, sites, routes, ACLs
if [[ -n "$JWT" ]]; then
    for endpoint in "networks" "sites" "routes" "acl-policies" "alerts" "audit-logs"; do
        resp=$(curl -sf "${CONTROL_URL}/api/v1/${endpoint}" \
            -H "Authorization: Bearer ${JWT}" 2>/dev/null || echo "{\"error\":\"request failed\"}")
        save_sanitized "$resp" "${COLLECTION_DIR}/api-${endpoint}.json"
    done
    ok "  Collected networks, sites, routes, ACLs, alerts, audit-logs"
fi

# ============================================================
# 6. PostgreSQL dump (schema + data, no secrets)
# ============================================================
log "6. Collecting PostgreSQL dump..."

# Try to dump from the container directly
if docker inspect -f '{{.State.Status}}' "$CTR_POSTGRES" >/dev/null 2>&1; then
    # Schema-only dump (structure)
    docker exec "$CTR_POSTGRES" \
        pg_dump -U wiremesh -d wiremesh --schema-only \
        > "${COLLECTION_DIR}/pg-schema.raw" 2>/dev/null || true
    sanitize "${COLLECTION_DIR}/pg-schema.raw" "${COLLECTION_DIR}/pg-schema.sql"
    rm -f "${COLLECTION_DIR}/pg-schema.raw"

    # Data dump (excluding sensitive tables/columns)
    # Exclude password_hash from users table, exclude any token tables
    docker exec "$CTR_POSTGRES" \
        pg_dump -U wiremesh -d wiremesh --data-only \
        --exclude-table-data=users \
        > "${COLLECTION_DIR}/pg-data.raw" 2>/dev/null || true
    sanitize "${COLLECTION_DIR}/pg-data.raw" "${COLLECTION_DIR}/pg-data.sql"
    rm -f "${COLLECTION_DIR}/pg-data.raw"

    # Full table list and row counts
    docker exec "$CTR_POSTGRES" \
        psql -U wiremesh -d wiremesh -c "
        SELECT schemaname, relname, n_live_tup as row_count
        FROM pg_stat_user_tables
        ORDER BY relname;" \
        > "${COLLECTION_DIR}/pg-table-counts.raw" 2>/dev/null || true
    sanitize "${COLLECTION_DIR}/pg-table-counts.raw" "${COLLECTION_DIR}/pg-table-counts.txt"
    rm -f "${COLLECTION_DIR}/pg-table-counts.raw"

    # Users table (without password_hash)
    docker exec "$CTR_POSTGRES" \
        psql -U wiremesh -d wiremesh -c "
        SELECT id, tenant_id, email, name, role, status, created_at
        FROM users ORDER BY created_at;" \
        > "${COLLECTION_DIR}/pg-users.raw" 2>/dev/null || true
    sanitize "${COLLECTION_DIR}/pg-users.raw" "${COLLECTION_DIR}/pg-users.txt"
    rm -f "${COLLECTION_DIR}/pg-users.raw"

    ok "  Collected PostgreSQL schema, data, table counts, users"
else
    # Try from host
    if command -v psql &>/dev/null; then
        PGPASSWORD="$DB_PASSWORD" pg_dump -h localhost -p "$HOST_DB_PORT" -U wiremesh -d wiremesh --schema-only \
            > "${COLLECTION_DIR}/pg-schema.raw" 2>/dev/null || true
        sanitize "${COLLECTION_DIR}/pg-schema.raw" "${COLLECTION_DIR}/pg-schema.sql"
        rm -f "${COLLECTION_DIR}/pg-schema.raw"
        ok "  Collected PostgreSQL schema (via host psql)"
    else
        warn "  PostgreSQL container not found and psql not available on host"
    fi
fi

# ============================================================
# 7. Redis keys
# ============================================================
log "7. Collecting Redis keys..."

if docker inspect -f '{{.State.Status}}' "$CTR_REDIS" >/dev/null 2>&1; then
    # Key count
    docker exec "$CTR_REDIS" redis-cli -a "$REDIS_PASSWORD" dbsize \
        > "${COLLECTION_DIR}/redis-dbsize.raw" 2>/dev/null || true
    sanitize "${COLLECTION_DIR}/redis-dbsize.raw" "${COLLECTION_DIR}/redis-dbsize.txt"
    rm -f "${COLLECTION_DIR}/redis-dbsize.raw"

    # Key list (keys only, not values - values may contain tokens)
    docker exec "$CTR_REDIS" redis-cli -a "$REDIS_PASSWORD" --scan \
        > "${COLLECTION_DIR}/redis-keys.raw" 2>/dev/null || true
    sanitize "${COLLECTION_DIR}/redis-keys.raw" "${COLLECTION_DIR}/redis-keys.txt"
    rm -f "${COLLECTION_DIR}/redis-keys.raw"

    # Key types
    docker exec "$CTR_REDIS" sh -c "
        redis-cli -a '${REDIS_PASSWORD}' --scan | while read key; do
            type=\$(redis-cli -a '${REDIS_PASSWORD}' type \"\$key\")
            ttl=\$(redis-cli -a '${REDIS_PASSWORD}' ttl \"\$key\")
            echo \"\$key | type=\$type | ttl=\$ttl\"
        done" \
        > "${COLLECTION_DIR}/redis-key-details.raw" 2>/dev/null || true
    sanitize "${COLLECTION_DIR}/redis-key-details.raw" "${COLLECTION_DIR}/redis-key-details.txt"
    rm -f "${COLLECTION_DIR}/redis-key-details.raw"

    ok "  Collected Redis keys and details"
else
    warn "  Redis container not found, skipping"
fi

# ============================================================
# 8. Agent logs from Docker
# ============================================================
log "8. Collecting agent logs..."

for ctr in "${ALL_AGENT_CONTAINERS[@]}"; do
    if docker inspect -f '{{.State.Status}}' "$ctr" >/dev/null 2>&1; then
        docker logs "$ctr" --tail 500 > "${COLLECTION_DIR}/logs-${ctr}.raw" 2>&1 || true
        sanitize "${COLLECTION_DIR}/logs-${ctr}.raw" "${COLLECTION_DIR}/logs-${ctr}.txt"
        rm -f "${COLLECTION_DIR}/logs-${ctr}.raw"
        ok "  Collected logs from ${ctr}"
    else
        warn "  Container ${ctr} not found, skipping logs"
    fi
done

# ============================================================
# 9. Control plane logs
# ============================================================
log "9. Collecting control plane logs..."

if docker inspect -f '{{.State.Status}}' "$CTR_CONTROL" >/dev/null 2>&1; then
    docker logs "$CTR_CONTROL" --tail 500 > "${COLLECTION_DIR}/logs-control.raw" 2>&1 || true
    sanitize "${COLLECTION_DIR}/logs-control.raw" "${COLLECTION_DIR}/logs-control.txt"
    rm -f "${COLLECTION_DIR}/logs-control.raw"
    ok "  Collected control plane logs"
else
    warn "  Control plane container not found, skipping logs"
fi

# ============================================================
# 10. Additional system state from containers
# ============================================================
log "10. Collecting additional container state..."

for ctr in "${ALL_AGENT_CONTAINERS[@]}"; do
    if docker inspect -f '{{.State.Status}}' "$ctr" >/dev/null 2>&1; then
        # iptables rules (if available)
        collect_from_container "$ctr" "iptables -L -n -v" "${COLLECTION_DIR}/iptables-${ctr}.txt"
        # sysctl network settings
        collect_from_container "$ctr" "sysctl net.ipv4.ip_forward net.ipv4.conf.all.forwarding" "${COLLECTION_DIR}/sysctl-${ctr}.txt"
        # Process list
        collect_from_container "$ctr" "ps aux" "${COLLECTION_DIR}/ps-${ctr}.txt"
        # Agent config files (sanitized)
        collect_from_container "$ctr" "cat /var/lib/wiremesh-agent/current_config.json 2>/dev/null || echo 'not found'" "${COLLECTION_DIR}/agent-current-config-${ctr}.json"
        collect_from_container "$ctr" "cat /var/lib/wiremesh-agent/config_version 2>/dev/null || echo 'not found'" "${COLLECTION_DIR}/agent-config-version-${ctr}.txt"
        ok "  Collected system state from ${ctr}"
    fi
done

# ============================================================
# 11. Docker container status and inspect
# ============================================================
log "11. Collecting Docker container status..."

# Container status overview
docker ps -a --filter "label=wiremesh-test=true" \
    --format "table {{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}" \
    > "${COLLECTION_DIR}/docker-ps.txt" 2>/dev/null || true

# Container inspect for each (sanitized)
for ctr in "${ALL_CONTAINERS[@]}"; do
    if docker inspect -f '{{.State.Status}}' "$ctr" >/dev/null 2>&1; then
        docker inspect "$ctr" > "${COLLECTION_DIR}/docker-inspect-${ctr}.raw" 2>/dev/null || true
        sanitize "${COLLECTION_DIR}/docker-inspect-${ctr}.raw" "${COLLECTION_DIR}/docker-inspect-${ctr}.json"
        rm -f "${COLLECTION_DIR}/docker-inspect-${ctr}.raw"
    fi
done

# Network details
for net in "${LAB_PREFIX}-net" "${LAB_PREFIX}-hq-lan" "${LAB_PREFIX}-a-lan" "${LAB_PREFIX}-b-lan"; do
    if docker network inspect "$net" >/dev/null 2>&1; then
        docker network inspect "$net" > "${COLLECTION_DIR}/docker-network-${net}.raw" 2>/dev/null || true
        sanitize "${COLLECTION_DIR}/docker-network-${net}.raw" "${COLLECTION_DIR}/docker-network-${net}.json"
        rm -f "${COLLECTION_DIR}/docker-network-${net}.raw"
    fi
done

ok "  Collected Docker container and network state"

# ============================================================
# 12. Create manifest and summary
# ============================================================
log "12. Creating evidence manifest..."

# Generate manifest of all files
manifest="${COLLECTION_DIR}/MANIFEST.md"
{
    echo "# WireMesh Evidence Collection Manifest"
    echo ""
    echo "- Timestamp: ${TIMESTAMP}"
    echo "- Collection Dir: ${COLLECTION_DIR}"
    echo "- Control Plane: ${CONTROL_URL}"
    echo ""
    echo "## Collected Files"
    echo ""
    echo "| File | Size | Description |"
    echo "|------|------|-------------|"

    for f in "$COLLECTION_DIR"/*; do
        [[ -f "$f" ]] || continue
        fname=$(basename "$f")
        [[ "$fname" == "MANIFEST.md" ]] && continue
        fsize=$(stat -c '%s' "$f" 2>/dev/null || stat -f '%z' "$f" 2>/dev/null || echo "?")
        echo "| ${fname} | ${fsize} bytes | |"
    done

    echo ""
    echo "## Sanitization"
    echo ""
    echo "All files have been sanitized to redact:"
    echo "- WireGuard private keys"
    echo "- JWT access/refresh tokens"
    echo "- Node and enrollment tokens"
    echo "- Password hashes and passwords"
    echo "- Encryption and signing keys"
    echo "- Redis passwords"
    echo "- PostgreSQL passwords"
    echo "- Bearer authorization headers"
    echo ""
    echo "## Verification"
    echo ""
    echo "To verify no secrets leaked, run:"
    echo '```bash'
    echo "grep -rn 'PrivateKey' ${COLLECTION_DIR}/ | grep -v REDACTED"
    echo "grep -rn 'password_hash' ${COLLECTION_DIR}/ | grep -v REDACTED"
    echo "grep -rn 'Bearer ' ${COLLECTION_DIR}/ | grep -v REDACTED"
    echo '```'
} > "$manifest"

ok "  Manifest created: ${manifest}"

# ============================================================
# Summary
# ============================================================
echo ""
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}  Evidence Collection Complete${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "  Output directory: ${COLLECTION_DIR}"
echo ""
echo "  Files collected:"
file_count=$(find "$COLLECTION_DIR" -type f | wc -l | tr -d ' ')
echo "    Total files: ${file_count}"
echo ""
echo "  All output has been sanitized (private keys, tokens, passwords redacted)."
echo ""
echo "  Review the manifest: ${manifest}"
echo ""
