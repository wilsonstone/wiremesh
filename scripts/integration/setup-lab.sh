#!/bin/bash
#
# WireMesh Integration Test Lab Setup
# Version: 0.1.0
#
# Sets up a 3-node test lab using Docker containers with NET_ADMIN capability.
# Topology:
#
#   [hq-lan] --- [hub] ====== [spoke-a] --- [a-lan]
#                   |   \\       |
#                   |    \\      |
#               [control-api]  [spoke-b] --- [b-lan]
#                   |        
#              [postgres] [redis]
#
# Usage:
#   sudo ./setup-lab.sh [--no-build] [--timeout 120]
#

set -euo pipefail

# --- Project root ---
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
INTEGRATION_DIR="$SCRIPT_DIR"

# --- Colors ---
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# --- Logging ---
log()  { echo -e "${BLUE}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [SETUP]${NC} $1"; }
ok()   { echo -e "${GREEN}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [OK]${NC} $1"; }
warn() { echo -e "${YELLOW}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [WARN]${NC} $1"; }
err()  { echo -e "${RED}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [ERROR]${NC} $1" >&2; }

# --- Configuration ---
LAB_PREFIX="wmtest"
NETWORK_MAIN="${LAB_PREFIX}-net"
NETWORK_HQ_LAN="${LAB_PREFIX}-hq-lan"
NETWORK_A_LAN="${LAB_PREFIX}-a-lan"
NETWORK_B_LAN="${LAB_PREFIX}-b-lan"

# Container names
CTR_POSTGRES="${LAB_PREFIX}-postgres"
CTR_REDIS="${LAB_PREFIX}-redis"
CTR_CONTROL="${LAB_PREFIX}-control"
CTR_HUB="${LAB_PREFIX}-hub"
CTR_SPOKE_A="${LAB_PREFIX}-spoke-a"
CTR_SPOKE_B="${LAB_PREFIX}-spoke-b"
CTR_HQ_LAN="${LAB_PREFIX}-hq-lan"
CTR_A_LAN="${LAB_PREFIX}-a-lan"
CTR_B_LAN="${LAB_PREFIX}-b-lan"

# Image names
IMG_CONTROL="wiremesh/control-api:test"
IMG_AGENT="wiremesh/agent:test"

# Test credentials
ADMIN_EMAIL="admin@wiremesh.local"
ADMIN_PASSWORD="admin"

# Test secrets (not for production use)
JWT_SECRET="test-jwt-secret-32chars-minimum!!"
CONFIG_SIGNING_KEY="test-config-signing-key-32ch!!"
ENCRYPTION_KEY="0123456789abcdef0123456789abcdef"
DB_PASSWORD="testdbpass123"
REDIS_PASSWORD="testredispass123"

# Host-published ports (non-conflicting)
HOST_CONTROL_PORT=18080
HOST_DB_PORT=15432
HOST_REDIS_PORT=16379

# --- Parse args ---
NO_BUILD=false
TIMEOUT=120
while [[ $# -gt 0 ]]; do
    case $1 in
        --no-build)   NO_BUILD=true; shift ;;
        --timeout)    TIMEOUT="$2"; shift 2 ;;
        --help|-h)
            echo "Usage: $0 [--no-build] [--timeout SECONDS]"
            echo ""
            echo "Options:"
            echo "  --no-build      Skip building Docker images (assume already built)"
            echo "  --timeout N     Max seconds to wait for services (default: 120)"
            exit 0 ;;
        *) err "Unknown option: $1"; exit 1 ;;
    esac
done

# --- State tracking for trap ---
LAB_SETUP_SUCCESS=false

# --- Cleanup function (used on failure) ---
cleanup_on_failure() {
    if [[ "$LAB_SETUP_SUCCESS" == "true" ]]; then
        return
    fi
    warn "Setup failed - cleaning up partial lab..."
    bash "$INTEGRATION_DIR/cleanup-lab.sh" 2>/dev/null || true
    warn "Cleanup complete."
}

trap cleanup_on_failure EXIT

# --- Helpers ---
wait_for_http() {
    local url="$1"
    local name="$2"
    local elapsed=0
    log "Waiting for $name at $url ..."
    while [[ $elapsed -lt $TIMEOUT ]]; do
        if curl -sf --connect-timeout 3 "$url" >/dev/null 2>&1; then
            ok "$name is healthy (${elapsed}s)"
            return 0
        fi
        sleep 2
        elapsed=$((elapsed + 2))
    done
    err "Timed out waiting for $name after ${TIMEOUT}s"
    return 1
}

wait_for_container() {
    local container="$1"
    local elapsed=0
    log "Waiting for container $container to be running..."
    while [[ $elapsed -lt $TIMEOUT ]]; do
        local status
        status=$(docker inspect -f '{{.State.Status}}' "$container" 2>/dev/null || echo "missing")
        if [[ "$status" == "running" ]]; then
            ok "Container $container is running"
            return 0
        fi
        sleep 2
        elapsed=$((elapsed + 2))
    done
    err "Timed out waiting for container $container"
    return 1
}

# Get a JSON field from a curl response using python3
json_field() {
    local json="$1"
    local field="$2"
    echo "$json" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('$field',''))" 2>/dev/null || echo ""
}

# Authenticate and print JWT access token
get_jwt() {
    local resp
    resp=$(curl -sf -X POST "http://localhost:${HOST_CONTROL_PORT}/api/v1/auth/login" \
        -H "Content-Type: application/json" \
        -d "{\"email\":\"${ADMIN_EMAIL}\",\"password\":\"${ADMIN_PASSWORD}\"}" 2>/dev/null) || return 1
    json_field "$resp" "access_token"
}

# ============================================================
# Step 0: Pre-flight checks
# ============================================================
log "Step 0: Pre-flight checks"

if [[ "$EUID" -ne 0 ]]; then
    warn "Not running as root. Some operations may fail."
    warn "Consider running with sudo."
fi

if ! command -v docker &>/dev/null; then
    err "Docker is not installed. Install Docker and try again."
    exit 1
fi

if ! docker info >/dev/null 2>&1; then
    err "Docker daemon is not running. Start Docker and try again."
    exit 1
fi

if ! command -v curl &>/dev/null; then
    err "curl is required but not found."
    exit 1
fi

if ! command -v python3 &>/dev/null; then
    err "python3 is required for JSON parsing but not found."
    exit 1
fi

ok "Pre-flight checks passed"

# ============================================================
# Step 1: Clean up any existing lab (idempotent)
# ============================================================
log "Step 1: Cleaning up any existing test lab..."
bash "$INTEGRATION_DIR/cleanup-lab.sh" 2>/dev/null || true
ok "Previous lab cleaned up"

# ============================================================
# Step 2: Build Docker images (if needed)
# ============================================================
if [[ "$NO_BUILD" == "false" ]]; then
    log "Step 2: Building Docker images..."

    # Check if images exist
    NEED_CONTROL_BUILD=true
    NEED_AGENT_BUILD=true
    if docker image inspect "$IMG_CONTROL" >/dev/null 2>&1; then
        warn "Control plane image already exists: $IMG_CONTROL (use --no-build to skip)"
        NEED_CONTROL_BUILD=false
    fi
    if docker image inspect "$IMG_AGENT" >/dev/null 2>&1; then
        warn "Agent image already exists: $IMG_AGENT (use --no-build to skip)"
        NEED_AGENT_BUILD=false
    fi

    if [[ "$NEED_CONTROL_BUILD" == "true" ]]; then
        log "Building control plane image ($IMG_CONTROL)..."
        docker build -t "$IMG_CONTROL" \
            -f "$PROJECT_ROOT/deploy/docker/control-api.Dockerfile" \
            "$PROJECT_ROOT"
        ok "Control plane image built"
    fi

    if [[ "$NEED_AGENT_BUILD" == "true" ]]; then
        log "Building agent image ($IMG_AGENT)..."
        docker build -t "$IMG_AGENT" \
            -f "$PROJECT_ROOT/deploy/docker/agent.Dockerfile" \
            "$PROJECT_ROOT"
        ok "Agent image built"
    fi
else
    log "Step 2: Skipping image build (--no-build)"
    # Verify images exist
    docker image inspect "$IMG_CONTROL" >/dev/null 2>&1 || { err "Image $IMG_CONTROL not found. Build it first or remove --no-build."; exit 1; }
    docker image inspect "$IMG_AGENT" >/dev/null 2>&1 || { err "Image $IMG_AGENT not found. Build it first or remove --no-build."; exit 1; }
fi

# ============================================================
# Step 3: Create Docker networks
# ============================================================
log "Step 3: Creating Docker networks..."

create_network() {
    local name="$1"
    if docker network inspect "$name" >/dev/null 2>&1; then
        warn "Network $name already exists, reusing"
    else
        docker network create --driver bridge "$name" >/dev/null
        ok "Network created: $name"
    fi
}

create_network "$NETWORK_MAIN"
create_network "$NETWORK_HQ_LAN"
create_network "$NETWORK_A_LAN"
create_network "$NETWORK_B_LAN"

# ============================================================
# Step 4: Start PostgreSQL
# ============================================================
log "Step 4: Starting PostgreSQL..."

if docker ps -a --format '{{.Names}}' | grep -q "^${CTR_POSTGRES}$"; then
    docker rm -f "$CTR_POSTGRES" >/dev/null 2>&1 || true
fi

docker run -d \
    --name "$CTR_POSTGRES" \
    --network "$NETWORK_MAIN" \
    -e POSTGRES_DB=wiremesh \
    -e POSTGRES_USER=wiremesh \
    -e POSTGRES_PASSWORD="$DB_PASSWORD" \
    -p "${HOST_DB_PORT}:5432" \
    --health-cmd="pg_isready -U wiremesh -d wiremesh" \
    --health-interval=5s \
    --health-timeout=3s \
    --health-retries=10 \
    postgres:16-alpine >/dev/null

ok "PostgreSQL container started: $CTR_POSTGRES"

# Wait for PostgreSQL health
log "Waiting for PostgreSQL to be healthy..."
elapsed=0
while [[ $elapsed -lt $TIMEOUT ]]; do
    health=$(docker inspect -f '{{.State.Health.Status}}' "$CTR_POSTGRES" 2>/dev/null || echo "none")
    if [[ "$health" == "healthy" ]]; then
        ok "PostgreSQL is healthy"
        break
    fi
    sleep 2
    elapsed=$((elapsed + 2))
    if [[ $elapsed -ge $TIMEOUT ]]; then
        err "PostgreSQL did not become healthy within ${TIMEOUT}s"
        exit 1
    fi
done

# ============================================================
# Step 5: Start Redis
# ============================================================
log "Step 5: Starting Redis..."

if docker ps -a --format '{{.Names}}' | grep -q "^${CTR_REDIS}$"; then
    docker rm -f "$CTR_REDIS" >/dev/null 2>&1 || true
fi

docker run -d \
    --name "$CTR_REDIS" \
    --network "$NETWORK_MAIN" \
    -e REDIS_PASSWORD="$REDIS_PASSWORD" \
    -p "${HOST_REDIS_PORT}:6379" \
    --health-cmd="redis-cli -a ${REDIS_PASSWORD} ping | grep -q PONG" \
    --health-interval=5s \
    --health-timeout=3s \
    --health-retries=10 \
    redis:7-alpine \
    redis-server --requirepass "$REDIS_PASSWORD" --maxmemory 256mb --maxmemory-policy allkeys-lru >/dev/null

ok "Redis container started: $CTR_REDIS"

# Wait for Redis health
log "Waiting for Redis to be healthy..."
elapsed=0
while [[ $elapsed -lt $TIMEOUT ]]; do
    health=$(docker inspect -f '{{.State.Health.Status}}' "$CTR_REDIS" 2>/dev/null || echo "none")
    if [[ "$health" == "healthy" ]]; then
        ok "Redis is healthy"
        break
    fi
    sleep 2
    elapsed=$((elapsed + 2))
    if [[ $elapsed -ge $TIMEOUT ]]; then
        err "Redis did not become healthy within ${TIMEOUT}s"
        exit 1
    fi
done

# ============================================================
# Step 6: Start Control Plane
# ============================================================
log "Step 6: Starting Control Plane..."

if docker ps -a --format '{{.Names}}' | grep -q "^${CTR_CONTROL}$"; then
    docker rm -f "$CTR_CONTROL" >/dev/null 2>&1 || true
fi

docker run -d \
    --name "$CTR_CONTROL" \
    --network "$NETWORK_MAIN" \
    -e ENV=development \
    -e POSTGRES_HOST="$CTR_POSTGRES" \
    -e POSTGRES_PORT=5432 \
    -e POSTGRES_DB=wiremesh \
    -e POSTGRES_USER=wiremesh \
    -e POSTGRES_PASSWORD="$DB_PASSWORD" \
    -e POSTGRES_SSLMODE=disable \
    -e REDIS_HOST="$CTR_REDIS" \
    -e REDIS_PORT=6379 \
    -e REDIS_PASSWORD="$REDIS_PASSWORD" \
    -e JWT_SECRET="$JWT_SECRET" \
    -e CONFIG_SIGNING_KEY="$CONFIG_SIGNING_KEY" \
    -e ENCRYPTION_KEY="$ENCRYPTION_KEY" \
    -e CONTROL_API_HOST=0.0.0.0 \
    -e CONTROL_API_PORT=8080 \
    -e LOG_LEVEL=debug \
    -e LOG_FORMAT=text \
    -e AGENT_TIME_SKEW_SECONDS=300 \
    -e FULL_MESH_MAX_NODES=20 \
    -e DEFAULT_TUNNEL_CIDR=10.200.0.0/16 \
    -e DEFAULT_MTU=1380 \
    -p "${HOST_CONTROL_PORT}:8080" \
    --health-cmd="wget -q --spider http://localhost:8080/health || exit 1" \
    --health-interval=5s \
    --health-timeout=3s \
    --health-retries=15 \
    "$IMG_CONTROL" serve >/dev/null

ok "Control plane container started: $CTR_CONTROL"

# Wait for control plane health
wait_for_http "http://localhost:${HOST_CONTROL_PORT}/health" "Control Plane API"

# ============================================================
# Step 7: Authenticate and create network + nodes
# ============================================================
log "Step 7: Setting up network and nodes in control plane..."

# Login
JWT=$(get_jwt) || { err "Failed to authenticate to control plane"; exit 1; }
[[ -n "$JWT" ]] || { err "Empty JWT token received"; exit 1; }
ok "Authenticated as admin"

# Create a network
log "Creating test network 'testmesh'..."
NET_RESP=$(curl -sf -X POST "http://localhost:${HOST_CONTROL_PORT}/api/v1/networks" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer ${JWT}" \
    -d '{
        "name": "testmesh",
        "description": "Integration test mesh network",
        "topology": "full_mesh",
        "cidr": "10.200.0.0/16",
        "mtu": 1380
    }' 2>/dev/null) || { err "Failed to create network"; exit 1; }

NET_ID=$(json_field "$NET_RESP" "id")
[[ -n "$NET_ID" ]] || { err "Failed to extract network ID from response: $NET_RESP"; exit 1; }
ok "Network created: $NET_ID"

# Helper: create a node and generate enrollment token
# All logging goes to stderr; only the result (node_id|token) goes to stdout
create_node_and_token() {
    local name="$1"
    local site_name="$2"
    local lan_cidr="$3"

    log "Creating node: $name..." >&2

    # Create site
    local site_resp
    site_resp=$(curl -sf -X POST "http://localhost:${HOST_CONTROL_PORT}/api/v1/sites" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer ${JWT}" \
        -d "{\"name\":\"${site_name}\",\"lan_cidr\":\"${lan_cidr}\"}" 2>/dev/null) || true
    local site_id
    site_id=$(json_field "$site_resp" "id")

    # Create node
    local node_resp
    node_resp=$(curl -sf -X POST "http://localhost:${HOST_CONTROL_PORT}/api/v1/nodes" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer ${JWT}" \
        -d "{\"name\":\"${name}\",\"network_id\":\"${NET_ID}\",\"site_id\":\"${site_id}\",\"role\":\"gateway\"}" 2>/dev/null) || { err "Failed to create node: $name"; exit 1; }

    local node_id
    node_id=$(json_field "$node_resp" "id")
    [[ -n "$node_id" ]] || { err "Failed to extract node ID for $name from: $node_resp"; exit 1; }
    ok "  Node created: $name (ID: $node_id)" >&2

    # Generate enrollment token
    local enroll_resp
    enroll_resp=$(curl -sf -X POST "http://localhost:${HOST_CONTROL_PORT}/api/v1/nodes/${node_id}/generate-enrollment" \
        -H "Authorization: Bearer ${JWT}" 2>/dev/null) || { err "Failed to generate enrollment token for $name"; exit 1; }

    local token
    token=$(json_field "$enroll_resp" "enrollment_token")
    [[ -n "$token" ]] || token=$(json_field "$enroll_resp" "token")
    [[ -n "$token" ]] || { err "Failed to extract enrollment token for $name from: $enroll_resp"; exit 1; }
    ok "  Enrollment token generated for $name" >&2

    # Print ONLY the result to stdout for caller to capture
    echo "${node_id}|${token}"
}

# Create 3 nodes
HUB_DATA=$(create_node_and_token "hub" "HQ" "192.168.10.0/24")
SPOKE_A_DATA=$(create_node_and_token "spoke-a" "BranchA" "192.168.20.0/24")
SPOKE_B_DATA=$(create_node_and_token "spoke-b" "BranchB" "192.168.30.0/24")

HUB_NODE_ID="${HUB_DATA%%|*}"
HUB_TOKEN="${HUB_DATA##*|}"
SPOKE_A_NODE_ID="${SPOKE_A_DATA%%|*}"
SPOKE_A_TOKEN="${SPOKE_A_DATA##*|}"
SPOKE_B_NODE_ID="${SPOKE_B_DATA%%|*}"
SPOKE_B_TOKEN="${SPOKE_B_DATA##*|}"

ok "All 3 nodes created with enrollment tokens"

# ============================================================
# Step 8: Start agent containers
# ============================================================
log "Step 8: Starting agent containers..."

# Common agent run options
run_agent() {
    local name="$1"
    local token="$2"
    local extra_networks="$3"

    log "  Starting agent: $name..."

    if docker ps -a --format '{{.Names}}' | grep -q "^${name}$"; then
        docker rm -f "$name" >/dev/null 2>&1 || true
    fi

    local run_cmd=(
        docker run -d
        --name "$name"
        --network "$NETWORK_MAIN"
        --cap-add NET_ADMIN
        --cap-add NET_RAW
        --cap-add SYS_MODULE
        --device /dev/net/tun
        --sysctl net.ipv4.ip_forward=1
        --sysctl net.ipv6.conf.all.disable_ipv6=0
        -e WIREMESH_SERVER_URL="http://${CTR_CONTROL}:8080"
        -e WIREMESH_ENROLLMENT_TOKEN="$token"
        -e WIREMESH_DATA_DIR="/var/lib/wiremesh-agent"
        -e WIREMESH_LOG_LEVEL=debug
        --label "wiremesh-test=true"
        --label "wiremesh-role=agent"
    )

    # Add extra network connections
    for net in $extra_networks; do
        run_cmd+=(--network "$net")
    done

    run_cmd+=("$IMG_AGENT")

    "${run_cmd[@]}" >/dev/null

    # Verify running
    wait_for_container "$name" || exit 1

    ok "  Agent started: $name"
}

run_agent "$CTR_HUB" "$HUB_TOKEN" "$NETWORK_HQ_LAN"
run_agent "$CTR_SPOKE_A" "$SPOKE_A_TOKEN" "$NETWORK_A_LAN"
run_agent "$CTR_SPOKE_B" "$SPOKE_B_TOKEN" "$NETWORK_B_LAN"

# ============================================================
# Step 9: Start LAN host containers
# ============================================================
log "Step 9: Starting LAN host containers..."

run_lan_host() {
    local name="$1"
    local network="$2"
    local ip_suffix="$3"

    log "  Starting LAN host: $name..."

    if docker ps -a --format '{{.Names}}' | grep -q "^${name}$"; then
        docker rm -f "$name" >/dev/null 2>&1 || true
    fi

    docker run -d \
        --name "$name" \
        --network "$network" \
        --ip "172.20.${ip_suffix}.100" \
        --label "wiremesh-test=true" \
        --label "wiremesh-role=lan-host" \
        alpine:3.19 \
        sleep infinity >/dev/null 2>&1 || docker run -d \
        --name "$name" \
        --network "$network" \
        --label "wiremesh-test=true" \
        --label "wiremesh-role=lan-host" \
        alpine:3.19 \
        sleep infinity >/dev/null

    # Install networking tools
    docker exec "$name" apk add --no-cache iputils iproute2 2>/dev/null || true

    wait_for_container "$name" || exit 1
    ok "  LAN host started: $name"
}

run_lan_host "$CTR_HQ_LAN" "$NETWORK_HQ_LAN" "10"
run_lan_host "$CTR_A_LAN" "$NETWORK_A_LAN" "20"
run_lan_host "$CTR_B_LAN" "$NETWORK_B_LAN" "30"

# ============================================================
# Step 10: Wait for agents to enroll and come online
# ============================================================
log "Step 10: Waiting for agents to enroll and report online..."

elapsed=0
ONLINE_COUNT=0
while [[ $elapsed -lt $TIMEOUT ]]; do
    sleep 5
    elapsed=$((elapsed + 5))

    # Query nodes via API
    nodes_resp=$(curl -sf "http://localhost:${HOST_CONTROL_PORT}/api/v1/nodes" \
        -H "Authorization: Bearer ${JWT}" 2>/dev/null) || continue

    # Count online nodes using python3
    ONLINE_COUNT=$(echo "$nodes_resp" | python3 -c "
import sys, json
try:
    data = json.load(sys.stdin)
    nodes = data if isinstance(data, list) else data.get('nodes', data.get('data', []))
    print(sum(1 for n in nodes if n.get('status', '').lower() in ('online', 'active')))
except:
    print(0)
" 2>/dev/null || echo 0)

    log "  Online nodes: ${ONLINE_COUNT}/3 (${elapsed}s elapsed)"

    if [[ "$ONLINE_COUNT" -ge 3 ]]; then
        ok "All 3 agents are online!"
        break
    fi

    if [[ $elapsed -ge $TIMEOUT ]]; then
        warn "Timeout: only ${ONLINE_COUNT}/3 agents came online after ${TIMEOUT}s"
        warn "Agents may still be enrolling. Check logs with: docker logs ${CTR_HUB}"
        break
    fi
done

# ============================================================
# Step 11: Output summary
# ============================================================
log "Step 11: Lab setup complete!"
echo ""
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}  WireMesh Test Lab - Ready${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "  Control Plane API:  http://localhost:${HOST_CONTROL_PORT}"
echo "  PostgreSQL:         localhost:${HOST_DB_PORT} (db: wiremesh, user: wiremesh)"
echo "  Redis:              localhost:${HOST_REDIS_PORT}"
echo ""
echo "  Admin Credentials:  ${ADMIN_EMAIL} / ${ADMIN_PASSWORD}"
echo "  Network ID:         ${NET_ID}"
echo ""
echo "  Nodes:"
echo "    hub      ID: ${HUB_NODE_ID}     Container: ${CTR_HUB}"
echo "    spoke-a  ID: ${SPOKE_A_NODE_ID}     Container: ${CTR_SPOKE_A}"
echo "    spoke-b  ID: ${SPOKE_B_NODE_ID}     Container: ${CTR_SPOKE_B}"
echo ""
echo "  LAN Hosts:"
echo "    ${CTR_HQ_LAN}  - behind hub"
echo "    ${CTR_A_LAN}   - behind spoke-a"
echo "    ${CTR_B_LAN}   - behind spoke-b"
echo ""
echo "  Online Status:      ${ONLINE_COUNT}/3 agents online"
echo ""
echo "  Containers:"
docker ps --filter "label=wiremesh-test=true" --format "    {{.Names}}\t{{.Status}}\t{{.Ports}}"
echo ""
echo "  Useful commands:"
echo "    ./scripts/integration/run-tests.sh        # Run all test scenarios"
echo "    ./scripts/integration/collect-evidence.sh  # Collect diagnostic evidence"
echo "    ./scripts/integration/cleanup-lab.sh       # Tear down the lab"
echo ""

# Save state for other scripts
STATE_FILE="${PROJECT_ROOT}/artifacts/lab-state.env"
mkdir -p "$(dirname "$STATE_FILE")"
cat > "$STATE_FILE" << EOF
# WireMesh test lab state - generated by setup-lab.sh
LAB_PREFIX="${LAB_PREFIX}"
NETWORK_MAIN="${NETWORK_MAIN}"
CTR_POSTGRES="${CTR_POSTGRES}"
CTR_REDIS="${CTR_REDIS}"
CTR_CONTROL="${CTR_CONTROL}"
CTR_HUB="${CTR_HUB}"
CTR_SPOKE_A="${CTR_SPOKE_A}"
CTR_SPOKE_B="${CTR_SPOKE_B}"
CTR_HQ_LAN="${CTR_HQ_LAN}"
CTR_A_LAN="${CTR_A_LAN}"
CTR_B_LAN="${CTR_B_LAN}"
HOST_CONTROL_PORT=${HOST_CONTROL_PORT}
HOST_DB_PORT=${HOST_DB_PORT}
HOST_REDIS_PORT=${HOST_REDIS_PORT}
ADMIN_EMAIL="${ADMIN_EMAIL}"
ADMIN_PASSWORD="${ADMIN_PASSWORD}"
JWT_SECRET="${JWT_SECRET}"
NETWORK_ID="${NET_ID}"
HUB_NODE_ID="${HUB_NODE_ID}"
SPOKE_A_NODE_ID="${SPOKE_A_NODE_ID}"
SPOKE_B_NODE_ID="${SPOKE_B_NODE_ID}"
ONLINE_COUNT=${ONLINE_COUNT}
EOF

ok "Lab state saved to ${STATE_FILE}"

LAB_SETUP_SUCCESS=true
echo -e "${GREEN}Setup completed successfully.${NC}"
