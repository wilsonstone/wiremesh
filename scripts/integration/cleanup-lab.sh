#!/bin/bash
#
# WireMesh Integration Test Lab Cleanup
# Version: 0.1.0
#
# Tears down the entire test lab: containers, networks, WireGuard interfaces,
# network namespaces, and nftables rules.
#
# Usage:
#   ./cleanup-lab.sh [--force]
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
log()  { echo -e "${BLUE}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [CLEANUP]${NC} $1"; }
ok()   { echo -e "${GREEN}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [OK]${NC} $1"; }
warn() { echo -e "${YELLOW}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [WARN]${NC} $1"; }
err()  { echo -e "${RED}[$(date '+%Y-%m-%dT%H:%M:%S%z')] [ERROR]${NC} $1" >&2; }

# --- Configuration ---
LAB_PREFIX="wmtest"

# Container names to remove
CONTAINERS=(
    "${LAB_PREFIX}-hub"
    "${LAB_PREFIX}-spoke-a"
    "${LAB_PREFIX}-spoke-b"
    "${LAB_PREFIX}-hq-lan"
    "${LAB_PREFIX}-a-lan"
    "${LAB_PREFIX}-b-lan"
    "${LAB_PREFIX}-control"
    "${LAB_PREFIX}-postgres"
    "${LAB_PREFIX}-redis"
)

# Networks to remove
NETWORKS=(
    "${LAB_PREFIX}-net"
    "${LAB_PREFIX}-hq-lan"
    "${LAB_PREFIX}-a-lan"
    "${LAB_PREFIX}-b-lan"
)

# WireGuard interface patterns to remove (from any namespace or container)
WG_INTERFACES=("wg0" "wgmesh" "wmtest-wg0")

# Parse args
FORCE=false
while [[ $# -gt 0 ]]; do
    case $1 in
        --force) FORCE=true; shift ;;
        --help|-h)
            echo "Usage: $0 [--force]"
            echo "  --force  Skip confirmation prompts"
            exit 0 ;;
        *) err "Unknown option: $1"; exit 1 ;;
    esac
done

# ============================================================
# Step 1: Stop and remove test containers
# ============================================================
log "Step 1: Stopping and removing test containers..."

removed=0
for ctr in "${CONTAINERS[@]}"; do
    if docker ps -a --format '{{.Names}}' 2>/dev/null | grep -q "^${ctr}$"; then
        log "  Removing container: $ctr"
        docker rm -f "$ctr" >/dev/null 2>&1 || true
        removed=$((removed + 1))
    fi
done

# Also remove any containers labeled with wiremesh-test
labeled_containers=$(docker ps -a --filter "label=wiremesh-test=true" --format '{{.Names}}' 2>/dev/null || true)
if [[ -n "$labeled_containers" ]]; then
    for ctr in $labeled_containers; do
        if ! printf '%s\n' "${CONTAINERS[@]}" | grep -q "^${ctr}$"; then
            log "  Removing labeled container: $ctr"
            docker rm -f "$ctr" >/dev/null 2>&1 || true
            removed=$((removed + 1))
        fi
    done
fi

if [[ $removed -eq 0 ]]; then
    ok "No test containers to remove"
else
    ok "Removed $removed container(s)"
fi

# ============================================================
# Step 2: Remove Docker networks
# ============================================================
log "Step 2: Removing Docker networks..."

removed=0
for net in "${NETWORKS[@]}"; do
    if docker network inspect "$net" >/dev/null 2>&1; then
        log "  Removing network: $net"
        docker network rm "$net" >/dev/null 2>&1 || {
            warn "  Could not remove network $net (may have endpoints attached)"
            # Force disconnect any remaining endpoints
            endpoints=$(docker network inspect "$net" --format '{{range .Containers}}{{.Name}} {{end}}' 2>/dev/null || true)
            for ep in $endpoints; do
                docker network disconnect -f "$net" "$ep" >/dev/null 2>&1 || true
            done
            sleep 1
            docker network rm "$net" >/dev/null 2>&1 || warn "  Network $net could not be removed"
        }
        removed=$((removed + 1))
    fi
done

if [[ $removed -eq 0 ]]; then
    ok "No test networks to remove"
else
    ok "Removed $removed network(s)"
fi

# ============================================================
# Step 3: Remove leftover WireGuard interfaces
# ============================================================
log "Step 3: Removing leftover WireGuard interfaces..."

if command -v ip &>/dev/null; then
    for iface in "${WG_INTERFACES[@]}"; do
        # Check host namespace
        if ip link show "$iface" >/dev/null 2>&1; then
            log "  Removing WireGuard interface: $iface"
            ip link del "$iface" 2>/dev/null || true
        fi
    done

    # Check network namespaces
    for ns in $(ip netns list 2>/dev/null | awk '{print $1}'); do
        for iface in "${WG_INTERFACES[@]}"; do
            if ip netns exec "$ns" ip link show "$iface" >/dev/null 2>&1; then
                log "  Removing WireGuard interface: $iface (ns: $ns)"
                ip netns exec "$ns" ip link del "$iface" 2>/dev/null || true
            fi
        done
    done
    ok "WireGuard interface cleanup done"
else
    warn "ip command not available, skipping WireGuard interface cleanup"
fi

# ============================================================
# Step 4: Remove leftover network namespaces
# ============================================================
log "Step 4: Removing leftover network namespaces..."

removed=0
if command -v ip &>/dev/null; then
    for ns in $(ip netns list 2>/dev/null | awk '{print $1}'); do
        # Remove namespaces that match our lab prefix or common test patterns
        if [[ "$ns" == *"${LAB_PREFIX}"* ]] || [[ "$ns" == "wmtest"* ]] || [[ "$ns" == "wiremesh-test"* ]]; then
            log "  Removing network namespace: $ns"
            ip netns del "$ns" 2>/dev/null || true
            removed=$((removed + 1))
        fi
    done
fi

if [[ $removed -eq 0 ]]; then
    ok "No test network namespaces to remove"
else
    ok "Removed $removed network namespace(s)"
fi

# ============================================================
# Step 5: Remove leftover nftables rules
# ============================================================
log "Step 5: Removing leftover nftables rules..."

if command -v nft &>/dev/null; then
    # Flush any wiremesh-specific tables/chains
    # Be careful - only flush our test-specific rules, not the entire ruleset
    for table in "wmtest_filter" "wmtest_nat" "wiremesh_test"; do
        if nft list table "$table" >/dev/null 2>&1; then
            log "  Flushing nft table: $table"
            nft delete table "$table" 2>/dev/null || true
        fi
    done

    # Check for wiremesh-specific chains in the filter table
    for chain in "wmtest_forward" "wmtest_input" "wiremesh_test_forward"; do
        if nft list chain inet filter "$chain" >/dev/null 2>&1; then
            log "  Removing nft chain: $chain (inet filter)"
            nft delete chain inet filter "$chain" 2>/dev/null || true
        fi
    done

    ok "nftables cleanup done"
else
    warn "nft command not available, skipping nftables cleanup"
fi

# ============================================================
# Step 6: Clean up Docker volumes (optional)
# ============================================================
log "Step 6: Checking for orphaned Docker volumes..."

orphaned_volumes=$(docker volume ls --filter "label=wiremesh-test=true" --format '{{.Name}}' 2>/dev/null || true)
if [[ -n "$orphaned_volumes" ]]; then
    for vol in $orphaned_volumes; do
        log "  Removing test volume: $vol"
        docker volume rm "$vol" >/dev/null 2>&1 || true
    done
    ok "Orphaned volumes removed"
else
    ok "No orphaned test volumes found"
fi

# ============================================================
# Step 7: Remove state file
# ============================================================
STATE_FILE="${PROJECT_ROOT}/artifacts/lab-state.env"
if [[ -f "$STATE_FILE" ]]; then
    log "Removing lab state file: $STATE_FILE"
    rm -f "$STATE_FILE"
    ok "State file removed"
fi

# ============================================================
# Summary
# ============================================================
echo ""
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}  Cleanup Complete${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "  All test containers, networks, WireGuard interfaces,"
echo "  network namespaces, and nftables rules have been removed."
echo ""
