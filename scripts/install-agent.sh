#!/bin/bash
#
# WireMesh Agent Installer
# Version: 0.1.0
#
# Usage:
#   curl -fsSL https://your-server/install-agent.sh | sudo bash -s -- --token <enrollment-token> --server https://your-server:8443
#
# Or download and run locally:
#   sudo ./install-agent.sh --token abc123 --server https://your-server:8443 [--name my-node] [--port 51820]
#

set -euo pipefail

# --- Configuration ---
WIREMESH_VERSION="0.1.0"
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="/etc/wiremesh"
DATA_DIR="/var/lib/wiremesh"
SERVICE_NAME="wiremesh-agent"
SERVICE_FILE="/etc/systemd/system/${SERVICE_NAME}.service"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log() { echo -e "${BLUE}[WireMesh]${NC} $1"; }
err() { echo -e "${RED}[Error]${NC} $1" >&2; exit 1; }
warn() { echo -e "${YELLOW}[Warning]${NC} $1"; }
ok() { echo -e "${GREEN}[OK]${NC} $1"; }

# --- Parse Arguments ---
ENROLLMENT_TOKEN=""
SERVER_URL=""
NODE_NAME=""
LISTEN_PORT=51820
SKIP_WG=false

while [[ $# -gt 0 ]]; do
    case $1 in
        --token)
            ENROLLMENT_TOKEN="$2"; shift 2 ;;
        --server)
            SERVER_URL="$2"; shift 2 ;;
        --name)
            NODE_NAME="$2"; shift 2 ;;
        --port)
            LISTEN_PORT="$2"; shift 2 ;;
        --skip-wg)
            SKIP_WG=true; shift ;;
        --help|-h)
            echo "WireMesh Agent Installer"
            echo ""
            echo "Usage: sudo ./install-agent.sh --token <token> --server <url> [options]"
            echo ""
            echo "Options:"
            echo "  --token <token>     Enrollment token (required)"
            echo "  --server <url>      Control plane URL (required, e.g. https://host:8443)"
            echo "  --name <name>       Node display name (defaults to hostname)"
            echo "  --port <port>       WireGuard listen port (default: 51820)"
            echo "  --skip-wg           Skip WireGuard installation (assume already installed)"
            echo "  -h, --help          Show this help message"
            exit 0 ;;
        *)
            err "Unknown option: $1" ;;
    esac
done

[[ -z "$ENROLLMENT_TOKEN" ]] && err "Enrollment token is required. Use --token <token>"
[[ -z "$SERVER_URL" ]] && err "Server URL is required. Use --server <url>"
[[ "$EUID" -ne 0 ]] && err "This script must be run as root"

# --- Detect Architecture ---
ARCH=$(uname -m)
case "$ARCH" in
    x86_64|amd64)  ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *)             err "Unsupported architecture: $ARCH" ;;
esac

OS=$(uname -s | tr '[:upper:]' '[:lower:]')

log "Detecting system... OS=$OS ARCH=$ARCH"

# --- Install Dependencies ---
install_deps() {
    if command -v apt-get &>/dev/null; then
        log "Installing dependencies (apt)..."
        apt-get update -qq
        apt-get install -yqq wireguard wireguard-tools nftables curl >/dev/null 2>&1 || true
    elif command -v yum &>/dev/null; then
        log "Installing dependencies (yum)..."
        yum install -y -q epel-release 2>/dev/null || true
        yum install -y -q wireguard-tools nftables curl >/dev/null 2>&1 || true
    elif command -v dnf &>/dev/null; then
        log "Installing dependencies (dnf)..."
        dnf install -y -q wireguard-tools nftables curl >/dev/null 2>&1 || true
    elif command -v pacman &>/dev/null; then
        log "Installing dependencies (pacman)..."
        pacman -Sy --noconfirm wireguard-tools nftables curl >/dev/null 2>&1 || true
    else
        warn "Could not detect package manager. Please install wireguard-tools and nftables manually."
    fi
}

if [[ "$SKIP_WG" == "false" ]]; then
    if ! command -v wg &>/dev/null; then
        install_deps
    fi
    command -v wg &>/dev/null || err "WireGuard (wg) is not installed. Install it manually or run with --skip-wg if already available."
    command -v nft &>/dev/null || warn "nftables (nft) is not installed. Firewall features will be unavailable."
fi

ok "Dependencies installed"

# --- Download/Build Agent Binary ---
download_agent() {
    local BINARY_NAME="wiremesh-agent"
    local DOWNLOAD_URL="${SERVER_URL%/}/downloads/wiremesh-agent-${OS}-${ARCH}"
    local TMP_FILE="/tmp/wiremesh-agent-${OS}-${ARCH}"

    log "Downloading WireMesh agent..."
    if curl -fsSL -o "$TMP_FILE" "$DOWNLOAD_URL" 2>/dev/null; then
        mv "$TMP_FILE" "${INSTALL_DIR}/${BINARY_NAME}"
        chmod 0755 "${INSTALL_DIR}/${BINARY_NAME}"
        ok "Agent binary installed to ${INSTALL_DIR}/${BINARY_NAME}"
    else
        warn "Could not download pre-built binary. Attempting to build from source..."
        build_from_source
    fi
}

build_from_source() {
    if ! command -v go &>/dev/null; then
        err "Go is required to build from source. Install Go 1.22+ or use a pre-built binary."
    fi
    log "Building WireMesh agent from source..."
    local TMP_DIR=$(mktemp -d)
    git clone --depth 1 https://github.com/wiremesh/wiremesh.git "$TMP_DIR/wiremesh" 2>/dev/null || \
        err "Could not clone repository"
    cd "$TMP_DIR/wiremesh/agent"
    CGO_ENABLED=0 go build -o "${INSTALL_DIR}/wiremesh-agent" ./cmd/agent
    chmod 0755 "${INSTALL_DIR}/wiremesh-agent"
    rm -rf "$TMP_DIR"
    ok "Agent built and installed to ${INSTALL_DIR}/wiremesh-agent"
}

if [[ -f "${INSTALL_DIR}/wiremesh-agent" ]]; then
    log "Agent binary already exists. Skipping download."
    ok "Agent binary found"
else
    download_agent
fi

# --- Create Directories ---
mkdir -p "$CONFIG_DIR" "$DATA_DIR"
chmod 0700 "$CONFIG_DIR" "$DATA_DIR"

# --- Generate Agent Config ---
if [[ -z "$NODE_NAME" ]]; then
    NODE_NAME=$(hostname)
fi

# Generate a temporary config that the agent will use for enrollment
cat > "${CONFIG_DIR}/agent.yaml" << EOF
server_url: "${SERVER_URL}"
enrollment_token: "${ENROLLMENT_TOKEN}"
node_name: "${NODE_NAME}"
listen_port: ${LISTEN_PORT}
data_dir: "${DATA_DIR}"
config_path: "${CONFIG_DIR}/current.json"
previous_config_path: "${CONFIG_DIR}/previous.json"
config_version_path: "${CONFIG_DIR}/version"
log_level: "info"
EOF

chmod 0600 "${CONFIG_DIR}/agent.yaml"
ok "Configuration written to ${CONFIG_DIR}/agent.yaml"

# --- Create Systemd Service ---
cat > "$SERVICE_FILE" << EOF
[Unit]
Description=WireMesh Agent - WireGuard Enterprise Networking
Documentation=https://github.com/wiremesh/wiremesh
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=${INSTALL_DIR}/wiremesh-agent -config ${CONFIG_DIR}/agent.yaml
Restart=on-failure
RestartSec=5
LimitNOFILE=65536

# Security hardening
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=${DATA_DIR} ${CONFIG_DIR} /var/run/wireguard
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectControlGroups=true
RestrictAddressFamilies=AF_INET AF_INET6 AF_NETLINK
RestrictNamespaces=true
LockPersonality=true
RestrictRealtime=true
RestrictSUIDSGID=true

# Capabilities (NET_ADMIN needed for WireGuard and routing)
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
EOF

ok "Systemd service created at ${SERVICE_FILE}"

# --- Enable and Start Service ---
log "Enabling and starting WireMesh agent service..."
systemctl daemon-reload
systemctl enable "${SERVICE_NAME}" 2>/dev/null
systemctl start "${SERVICE_NAME}"

# Wait for service to come up
sleep 2

if systemctl is-active --quiet "${SERVICE_NAME}"; then
    ok "WireMesh agent is running"
else
    err "WireMesh agent failed to start. Check journal: journalctl -u ${SERVICE_NAME} -e"
fi

# --- Print Summary ---
echo ""
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}  WireMesh Agent Installed Successfully ${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "  Node Name:     ${NODE_NAME}"
echo "  Server:        ${SERVER_URL}"
echo "  Listen Port:   ${LISTEN_PORT}"
echo "  Config:        ${CONFIG_DIR}/agent.yaml"
echo "  Service:       ${SERVICE_NAME}"
echo ""
echo "  Useful commands:"
echo "    systemctl status ${SERVICE_NAME}"
echo "    journalctl -u ${SERVICE_NAME} -f"
echo "    systemctl restart ${SERVICE_NAME}"
echo ""
echo -e "${YELLOW}  Note: The enrollment token will be consumed on first run.${NC}"
echo -e "${YELLOW}  After successful enrollment, the token in the config file${NC}"
echo -e "${YELLOW}  will be replaced with a long-lived node token.${NC}"
echo ""
