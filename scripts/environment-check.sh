#!/bin/bash
#
# WireMesh Environment Check
# Version: 0.1.0
#
# Checks the environment for all prerequisites needed to run WireMesh
# and its integration test suite.
#
# Output: Table with Status (OK / MISSING / WARNING) for each item
# Exit:   0 if all critical items OK, 1 if any critical item MISSING
#
# Usage:
#   ./scripts/environment-check.sh [--json]
#

set -euo pipefail

# --- Project root ---
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

# --- Colors ---
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# --- Logging ---
log()  { echo -e "${BLUE}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [CHECK]${NC} $1"; }

# --- Parse args ---
JSON_OUTPUT=false
while [[ $# -gt 0 ]]; do
    case $1 in
        --json) JSON_OUTPUT=true; shift ;;
        --help|-h)
            echo "Usage: $0 [--json]"
            echo ""
            echo "Checks the environment for WireMesh prerequisites."
            echo ""
            echo "Options:"
            echo "  --json  Output results as JSON instead of table"
            exit 0 ;;
        *) err "Unknown option: $1"; exit 1 ;;
    esac
done

# --- Result tracking ---
PASS_COUNT=0
WARN_COUNT=0
FAIL_COUNT=0
RESULTS=()

# Status constants
STATUS_OK="OK"
STATUS_WARN="WARNING"
STATUS_FAIL="MISSING"

# Helper: add a result
add_result() {
    local name="$1"
    local status="$2"
    local detail="$3"
    local critical="${4:-true}"

    RESULTS+=("${status}|${name}|${detail}|${critical}")

    case "$status" in
        "$STATUS_OK")   PASS_COUNT=$((PASS_COUNT + 1)) ;;
        "$STATUS_WARN") WARN_COUNT=$((WARN_COUNT + 1)) ;;
        "$STATUS_FAIL") FAIL_COUNT=$((FAIL_COUNT + 1)) ;;
    esac
}

# Helper: version comparison (returns 0 if installed >= required)
version_ge() {
    local installed="$1"
    local required="$2"
    # Use sort -V for version comparison
    if [[ "$(printf '%s\n%s\n' "$required" "$installed" | sort -V | head -1)" == "$required" ]]; then
        return 0
    fi
    return 1
}

# Helper: extract version number from string
extract_version() {
    echo "${1:-}" | grep -oE '[0-9]+\.[0-9]+(\.[0-9]+)?' | head -1
}

# Helper: check if port is available
port_available() {
    local port="$1"
    if command -v ss &>/dev/null; then
        if ss -tlnp 2>/dev/null | grep -q ":${port} " 2>/dev/null; then
            return 1
        fi
    elif command -v netstat &>/dev/null; then
        if netstat -tlnp 2>/dev/null | grep -q ":${port} " 2>/dev/null; then
            return 1
        fi
    elif command -v lsof &>/dev/null; then
        if lsof -i ":${port}" -sTCP:LISTEN >/dev/null 2>&1; then
            return 1
        fi
    fi
    return 0
}

# ============================================================
# Checks
# ============================================================

# --- Docker ---
log "Checking Docker..."

if command -v docker &>/dev/null; then
    DOCKER_VERSION=$(docker version --format '{{.Server.Version}}' 2>/dev/null || docker --version 2>/dev/null | extract_version)
    if docker info >/dev/null 2>&1; then
        add_result "Docker" "$STATUS_OK" "v${DOCKER_VERSION}, daemon running"
    else
        add_result "Docker" "$STATUS_FAIL" "v${DOCKER_VERSION}, but daemon NOT running"
    fi
else
    add_result "Docker" "$STATUS_FAIL" "docker command not found"
fi

# --- Docker Compose ---
log "Checking Docker Compose..."

if docker compose version >/dev/null 2>&1; then
    COMPOSE_VERSION=$(docker compose version --short 2>/dev/null || echo "unknown")
    add_result "Docker Compose" "$STATUS_OK" "v${COMPOSE_VERSION} (plugin)"
elif command -v docker-compose &>/dev/null; then
    COMPOSE_VERSION=$(docker-compose version --short 2>/dev/null || echo "unknown")
    add_result "Docker Compose" "$STATUS_OK" "v${COMPOSE_VERSION} (standalone)"
else
    add_result "Docker Compose" "$STATUS_FAIL" "docker compose not found"
fi

# --- Go ---
log "Checking Go..."

if command -v go &>/dev/null; then
    GO_VERSION=$(go version 2>/dev/null | grep -oE 'go[0-9]+\.[0-9]+(\.[0-9]+)?' | head -1 | sed 's/^go//')
    if version_ge "$GO_VERSION" "1.22"; then
        add_result "Go" "$STATUS_OK" "v${GO_VERSION} (>= 1.22)"
    else
        add_result "Go" "$STATUS_FAIL" "v${GO_VERSION} (requires >= 1.22)"
    fi
else
    add_result "Go" "$STATUS_WARN" "go not found (required for building from source)" "false"
fi

# --- Node.js ---
log "Checking Node.js..."

if command -v node &>/dev/null; then
    NODE_VERSION=$(node --version 2>/dev/null | sed 's/v//' )
    if version_ge "$NODE_VERSION" "18"; then
        add_result "Node.js" "$STATUS_OK" "v${NODE_VERSION} (>= 18)"
    else
        add_result "Node.js" "$STATUS_FAIL" "v${NODE_VERSION} (requires >= 18)"
    fi
else
    add_result "Node.js" "$STATUS_WARN" "node not found (required for web frontend)" "false"
fi

# --- npm ---
log "Checking npm..."

if command -v npm &>/dev/null; then
    NPM_VERSION=$(npm --version 2>/dev/null || echo "unknown")
    add_result "npm" "$STATUS_OK" "v${NPM_VERSION}"
else
    add_result "npm" "$STATUS_WARN" "npm not found (required for web frontend)" "false"
fi

# --- wg (WireGuard) ---
log "Checking WireGuard tools..."

if command -v wg &>/dev/null; then
    WG_VERSION=$(wg --version 2>/dev/null | head -1 || echo "unknown")
    # Check if kernel module is loaded
    if lsmod 2>/dev/null | grep -q wireguard; then
        add_result "WireGuard (wg)" "$STATUS_OK" "${WG_VERSION}, kernel module loaded"
    elif [[ -d /sys/module/wireguard ]]; then
        add_result "WireGuard (wg)" "$STATUS_OK" "${WG_VERSION}, kernel module active"
    elif [[ -f /proc/modules ]] && grep -q wireguard /proc/modules 2>/dev/null; then
        add_result "WireGuard (wg)" "$STATUS_OK" "${WG_VERSION}, kernel module loaded"
    else
        # On macOS, wireguard-go may be used instead
        if [[ "$(uname -s)" == "Darwin" ]]; then
            add_result "WireGuard (wg)" "$STATUS_WARN" "${WG_VERSION}, kernel module check skipped (macOS userspace)"
        else
            add_result "WireGuard (wg)" "$STATUS_WARN" "${WG_VERSION}, kernel module NOT loaded (modprobe wireguard)"
        fi
    fi
else
    add_result "WireGuard (wg)" "$STATUS_FAIL" "wg command not found (install wireguard-tools)"
fi

# --- ip (iproute2) ---
log "Checking iproute2..."

if command -v ip &>/dev/null; then
    IP_VERSION=$(ip -V 2>/dev/null | extract_version || echo "unknown")
    add_result "ip (iproute2)" "$STATUS_OK" "v${IP_VERSION}"
else
    add_result "ip (iproute2)" "$STATUS_FAIL" "ip command not found (install iproute2)"
fi

# --- nft (nftables) ---
log "Checking nftables..."

if command -v nft &>/dev/null; then
    NFT_VERSION=$(nft --version 2>/dev/null | extract_version || echo "unknown")
    add_result "nft (nftables)" "$STATUS_OK" "v${NFT_VERSION}"
else
    add_result "nft (nftables)" "$STATUS_WARN" "nft command not found (install nftables)" "false"
fi

# --- ip_forward enabled ---
log "Checking IP forwarding..."

IP_FORWARD=$(cat /proc/sys/net/ipv4/ip_forward 2>/dev/null || echo "")
if [[ "$IP_FORWARD" == "1" ]]; then
    add_result "IP Forwarding" "$STATUS_OK" "net.ipv4.ip_forward=1"
elif [[ -n "$IP_FORWARD" ]]; then
    add_result "IP Forwarding" "$STATUS_WARN" "net.ipv4.ip_forward=0 (enable: sysctl -w net.ipv4.ip_forward=1)" "false"
else
    # macOS or other - check sysctl
    if [[ "$(uname -s)" == "Darwin" ]]; then
        PF=$(sysctl -n net.inet.ip.forwarding 2>/dev/null || echo "")
        if [[ "$PF" == "1" ]]; then
            add_result "IP Forwarding" "$STATUS_OK" "net.inet.ip.forwarding=1 (macOS)"
        else
            add_result "IP Forwarding" "$STATUS_WARN" "IP forwarding disabled (macOS)" "false"
        fi
    else
        add_result "IP Forwarding" "$STATUS_WARN" "Could not determine IP forwarding status" "false"
    fi
fi

# --- NET_ADMIN capability test ---
log "Checking NET_ADMIN capability..."

if [[ "$(uname -s)" == "Linux" ]]; then
    # Try creating a network namespace
    TEST_NS="wmtest-envcheck-$$"
    if ip netns add "$TEST_NS" 2>/dev/null; then
        ip netns del "$TEST_NS" 2>/dev/null || true
        add_result "NET_ADMIN capability" "$STATUS_OK" "Successfully created/deleted network namespace"
    else
        add_result "NET_ADMIN capability" "$STATUS_FAIL" "Cannot create network namespace (run as root or add CAP_NET_ADMIN)"
    fi
elif [[ "$(uname -s)" == "Darwin" ]]; then
    # macOS - check if running with sufficient privileges
    if [[ "$EUID" -eq 0 ]]; then
        add_result "NET_ADMIN capability" "$STATUS_OK" "Running as root (macOS)"
    else
        add_result "NET_ADMIN capability" "$STATUS_WARN" "Not running as root - some network operations may fail (macOS)" "false"
    fi
else
    add_result "NET_ADMIN capability" "$STATUS_WARN" "Cannot test on this OS" "false"
fi

# --- PostgreSQL connectivity ---
log "Checking PostgreSQL connectivity..."

PG_HOST="${POSTGRES_HOST:-localhost}"
PG_PORT="${POSTGRES_PORT:-5432}"
PG_USER="${POSTGRES_USER:-wiremesh}"

if docker ps --format '{{.Names}}' 2>/dev/null | grep -q "${LAB_PREFIX:-wmtest}-postgres\|postgres"; then
    add_result "PostgreSQL" "$STATUS_OK" "PostgreSQL container is running"
elif command -v pg_isready &>/dev/null; then
    if pg_isready -h "$PG_HOST" -p "$PG_PORT" -U "$PG_USER" >/dev/null 2>&1; then
        add_result "PostgreSQL" "$STATUS_OK" "Connected to ${PG_HOST}:${PG_PORT}"
    else
        add_result "PostgreSQL" "$STATUS_WARN" "pg_isready available but cannot connect to ${PG_HOST}:${PG_PORT}" "false"
    fi
elif command -v psql &>/dev/null; then
    if psql -h "$PG_HOST" -p "$PG_PORT" -U "$PG_USER" -c "SELECT 1" >/dev/null 2>&1; then
        add_result "PostgreSQL" "$STATUS_OK" "Connected to ${PG_HOST}:${PG_PORT}"
    else
        add_result "PostgreSQL" "$STATUS_WARN" "psql available but cannot connect to ${PG_HOST}:${PG_PORT}" "false"
    fi
else
    add_result "PostgreSQL" "$STATUS_WARN" "No PostgreSQL client found and no container running" "false"
fi

# --- Redis connectivity ---
log "Checking Redis connectivity..."

REDIS_HOST="${REDIS_HOST:-localhost}"
REDIS_PORT="${REDIS_PORT:-6379}"

if docker ps --format '{{.Names}}' 2>/dev/null | grep -q "${LAB_PREFIX:-wmtest}-redis\|redis"; then
    add_result "Redis" "$STATUS_OK" "Redis container is running"
elif command -v redis-cli &>/dev/null; then
    if redis-cli -h "$REDIS_HOST" -p "$REDIS_PORT" ping 2>/dev/null | grep -q PONG; then
        add_result "Redis" "$STATUS_OK" "Connected to ${REDIS_HOST}:${REDIS_PORT}"
    else
        add_result "Redis" "$STATUS_WARN" "redis-cli available but cannot connect to ${REDIS_HOST}:${REDIS_PORT}" "false"
    fi
else
    add_result "Redis" "$STATUS_WARN" "No Redis client found and no container running" "false"
fi

# --- Available disk space ---
log "Checking disk space..."

DISK_MIN_BYTES=1073741824  # 1 GB

if [[ "$(uname -s)" == "Darwin" ]]; then
    # macOS: use df with 512-byte blocks
    AVAILABLE_KB=$(df -k "${PROJECT_ROOT}" 2>/dev/null | tail -1 | awk '{print $4}')
else
    AVAILABLE_KB=$(df -k "${PROJECT_ROOT}" 2>/dev/null | tail -1 | awk '{print $4}')
fi

if [[ -n "${AVAILABLE_KB:-}" ]]; then
    AVAILABLE_BYTES=$((AVAILABLE_KB * 1024))
    AVAILABLE_GB=$(echo "scale=2; ${AVAILABLE_BYTES} / 1073741824" | bc 2>/dev/null || echo "${AVAILABLE_KB}KB")

    if [[ $AVAILABLE_BYTES -ge $DISK_MIN_BYTES ]]; then
        add_result "Disk Space" "$STATUS_OK" "${AVAILABLE_GB} GB available (>= 1 GB)"
    else
        add_result "Disk Space" "$STATUS_FAIL" "${AVAILABLE_GB} GB available (requires >= 1 GB)"
    fi
else
    add_result "Disk Space" "$STATUS_WARN" "Could not determine available disk space" "false"
fi

# --- Available memory ---
log "Checking available memory..."

MEM_MIN_BYTES=536870912  # 512 MB

if [[ "$(uname -s)" == "Darwin" ]]; then
    # macOS: use vm_stat
    PAGE_SIZE=$(vm_stat 2>/dev/null | head -1 | grep -oE '[0-9]+' || echo "4096")
    FREE_PAGES=$(vm_stat 2>/dev/null | grep "free:" | grep -oE '[0-9]+' || echo "0")
    SPECULATIVE_PAGES=$(vm_stat 2>/dev/null | grep "speculative:" | grep -oE '[0-9]+' || echo "0")
    INACTIVE_PAGES=$(vm_stat 2>/dev/null | grep "inactive:" | grep -oE '[0-9]+' || echo "0")
    MEM_FREE=$(( (FREE_PAGES + SPECULATIVE_PAGES + INACTIVE_PAGES) * PAGE_SIZE ))
elif [[ -f /proc/meminfo ]]; then
    # Linux: read from /proc/meminfo
    MEM_AVAILABLE_KB=$(grep MemAvailable /proc/meminfo 2>/dev/null | awk '{print $2}')
    if [[ -z "${MEM_AVAILABLE_KB:-}" ]]; then
        MEM_FREE_KB=$(grep MemFree /proc/meminfo 2>/dev/null | awk '{print $2}')
        BUFFERS_KB=$(grep Buffers /proc/meminfo 2>/dev/null | awk '{print $2}')
        CACHED_KB=$(grep "^Cached:" /proc/meminfo 2>/dev/null | awk '{print $2}')
        MEM_AVAILABLE_KB=$(( MEM_FREE_KB + BUFFERS_KB + CACHED_KB ))
    fi
    MEM_FREE=$(( MEM_AVAILABLE_KB * 1024 ))
else
    MEM_FREE=0
fi

if [[ $MEM_FREE -gt 0 ]]; then
    MEM_MB=$(( MEM_FREE / 1048576 ))
    if [[ $MEM_FREE -ge $MEM_MIN_BYTES ]]; then
        add_result "Available Memory" "$STATUS_OK" "${MEM_MB} MB available (>= 512 MB)"
    else
        add_result "Available Memory" "$STATUS_WARN" "${MEM_MB} MB available (recommended >= 512 MB)" "false"
    fi
else
    add_result "Available Memory" "$STATUS_WARN" "Could not determine available memory" "false"
fi

# --- Port availability ---
log "Checking port availability..."

PORTS=(5432 6379 8080 51820)
for port in "${PORTS[@]}"; do
    if port_available "$port"; then
        add_result "Port ${port}" "$STATUS_OK" "Available"
    else
        add_result "Port ${port}" "$STATUS_WARN" "In use (may conflict with test lab)" "false"
    fi
done

# --- System time / NTP sync ---
log "Checking system time..."

if [[ "$(uname -s)" == "Darwin" ]]; then
    # macOS: check if time sync is on
    if systemsetup -getusingnetworktime 2>/dev/null | grep -q "On"; then
        add_result "System Time (NTP)" "$STATUS_OK" "Network time sync is enabled (macOS)"
    else
        add_result "System Time (NTP)" "$STATUS_WARN" "Network time sync may be disabled (macOS)" "false"
    fi
else
    # Linux: check timedatectl or ntpq
    if command -v timedatectl &>/dev/null; then
        NTP_STATUS=$(timedatectl 2>/dev/null | grep "NTP service" || timedatectl 2>/dev/null | grep "NTP synchronized" || echo "")
        if echo "$NTP_STATUS" | grep -qi "yes\|active"; then
            add_result "System Time (NTP)" "$STATUS_OK" "NTP synchronized"
        else
            add_result "System Time (NTP)" "$STATUS_WARN" "NTP may not be synchronized: ${NTP_STATUS}" "false"
        fi
    elif command -v ntpq &>/dev/null; then
        if ntpq -p >/dev/null 2>&1; then
            add_result "System Time (NTP)" "$STATUS_OK" "NTP daemon running (ntpq)"
        else
            add_result "System Time (NTP)" "$STATUS_WARN" "NTP daemon not responding" "false"
        fi
    elif command -v chronyc &>/dev/null; then
        if chronyc tracking >/dev/null 2>&1; then
            add_result "System Time (NTP)" "$STATUS_OK" "Chrony NTP sync active"
        else
            add_result "System Time (NTP)" "$STATUS_WARN" "Chrony not synced" "false"
        fi
    else
        add_result "System Time (NTP)" "$STATUS_WARN" "No NTP client found (time sync important for agent signatures)" "false"
    fi
fi

# Also just show current system time
CURRENT_TIME=$(date -u '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null || echo "unknown")
add_result "Current System Time" "$STATUS_OK" "${CURRENT_TIME} (UTC)" "false"

# --- curl (needed by test scripts) ---
log "Checking curl..."
if command -v curl &>/dev/null; then
    add_result "curl" "$STATUS_OK" "Available"
else
    add_result "curl" "$STATUS_FAIL" "curl not found (required by test scripts)"
fi

# --- python3 (needed by test scripts) ---
log "Checking python3..."
if command -v python3 &>/dev/null; then
    PY_VERSION=$(python3 --version 2>/dev/null | extract_version || echo "unknown")
    add_result "python3" "$STATUS_OK" "v${PY_VERSION}"
else
    add_result "python3" "$STATUS_FAIL" "python3 not found (required by test scripts for JSON parsing)"
fi

# --- jq (optional) ---
log "Checking jq..."
if command -v jq &>/dev/null; then
    JQ_VERSION=$(jq --version 2>/dev/null || echo "available")
    add_result "jq (optional)" "$STATUS_OK" "${JQ_VERSION}" "false"
else
    add_result "jq (optional)" "$STATUS_WARN" "jq not found (useful for JSON parsing)" "false"
fi

# --- /dev/net/tun (Linux only) ---
log "Checking /dev/net/tun..."

if [[ "$(uname -s)" == "Linux" ]]; then
    if [[ -c /dev/net/tun ]]; then
        add_result "/dev/net/tun" "$STATUS_OK" "Device available"
    else
        add_result "/dev/net/tun" "$STATUS_FAIL" "Device not found (needed for WireGuard in containers: mknod /dev/net/tun c 10 200)"
    fi
else
    add_result "/dev/net/tun" "$STATUS_WARN" "Not applicable on this OS" "false"
fi

# ============================================================
# Output results
# ============================================================

if [[ "$JSON_OUTPUT" == "true" ]]; then
    # JSON output
    echo "{"
    echo "  \"summary\": {"
    echo "    \"passed\": ${PASS_COUNT},"
    echo "    \"warnings\": ${WARN_COUNT},"
    echo "    \"missing\": ${FAIL_COUNT}"
    echo "  },"
    echo "  \"checks\": ["
    first=true
    for result in "${RESULTS[@]}"; do
        IFS='|' read -r status name detail critical <<< "$result"
        if [[ "$first" != "true" ]]; then
            echo ","
        fi
        first=false
        printf '    {"name": "%s", "status": "%s", "detail": "%s", "critical": %s}' \
            "$name" "$status" "${detail//\"/\\\"}" "$critical"
    done
    echo ""
    echo "  ]"
    echo "}"
else
    # Table output
    echo ""
    echo -e "${BLUE}========================================${NC}"
    echo -e "${BLUE}  WireMesh Environment Check${NC}"
    echo -e "${BLUE}========================================${NC}"
    echo ""
    printf "  %-30s %-10s %s\n" "CHECK" "STATUS" "DETAIL"
    printf "  %-30s %-10s %s\n" "-----" "------" "------"
    for result in "${RESULTS[@]}"; do
        IFS='|' read -r status name detail critical <<< "$result"
        color="$NC"
        case "$status" in
            "$STATUS_OK")   color="$GREEN" ;;
            "$STATUS_WARN") color="$YELLOW" ;;
            "$STATUS_FAIL") color="$RED" ;;
        esac
        printf "  %-30s ${color}%-10s${NC} %s\n" "$name" "$status" "$detail"
    done
    echo ""
    echo -e "${BLUE}========================================${NC}"
    echo -e "${BLUE}  Summary${NC}"
    echo -e "${BLUE}========================================${NC}"
    echo ""
    printf "  ${GREEN}Passed:    %d${NC}\n" "$PASS_COUNT"
    printf "  ${YELLOW}Warnings:  %d${NC}\n" "$WARN_COUNT"
    printf "  ${RED}Missing:   %d${NC}\n" "$FAIL_COUNT"
    echo ""
fi

# ============================================================
# Exit code
# ============================================================

if [[ $FAIL_COUNT -gt 0 ]]; then
    echo -e "${RED}FAILED: ${FAIL_COUNT} critical item(s) missing.${NC}" >&2
    exit 1
fi

if [[ $WARN_COUNT -gt 0 ]]; then
    echo -e "${YELLOW}PASSED with ${WARN_COUNT} warning(s).${NC}" >&2
fi

echo -e "${GREEN}All critical checks passed.${NC}"
exit 0
