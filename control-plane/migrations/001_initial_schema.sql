-- ============================================================
-- WireMesh Database Schema - Initial Migration
-- Database: PostgreSQL 16+
-- ============================================================

-- Enable extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ============================================================
-- Tenants
-- ============================================================
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(100) NOT NULL UNIQUE,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    plan VARCHAR(50) NOT NULL DEFAULT 'free',
    node_quota INTEGER NOT NULL DEFAULT 50,
    network_quota INTEGER NOT NULL DEFAULT 5,
    settings JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Users
-- ============================================================
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    email VARCHAR(255) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    name VARCHAR(255) NOT NULL DEFAULT '',
    role VARCHAR(50) NOT NULL DEFAULT 'READ_ONLY',
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    totp_secret VARCHAR(255),
    totp_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, email)
);

-- ============================================================
-- Networks
-- ============================================================
CREATE TABLE networks (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    description TEXT DEFAULT '',
    topology_type VARCHAR(30) NOT NULL DEFAULT 'HUB_SPOKE',
    tunnel_cidr_ipv4 CIDR NOT NULL,
    tunnel_cidr_ipv6 CIDR,
    mtu INTEGER NOT NULL DEFAULT 1380 CHECK (mtu >= 576 AND mtu <= 65535),
    listen_port INTEGER NOT NULL DEFAULT 51820 CHECK (listen_port >= 1 AND listen_port <= 65535),
    dns_servers TEXT[] DEFAULT '{}',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    settings JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Sites
-- ============================================================
CREATE TABLE sites (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    country VARCHAR(100) DEFAULT '',
    province VARCHAR(100) DEFAULT '',
    city VARCHAR(100) DEFAULT '',
    address TEXT DEFAULT '',
    site_type VARCHAR(30) NOT NULL DEFAULT 'BRANCH',
    local_cidrs TEXT[] DEFAULT '{}',
    public_ip INET,
    isp VARCHAR(100) DEFAULT '',
    asn VARCHAR(20) DEFAULT '',
    latitude DECIMAL(10, 7),
    longitude DECIMAL(10, 7),
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Nodes
-- ============================================================
CREATE TABLE nodes (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    site_id UUID REFERENCES sites(id) ON DELETE SET NULL,
    name VARCHAR(255) NOT NULL,
    node_type VARCHAR(20) NOT NULL DEFAULT 'GATEWAY',
    hostname VARCHAR(255) DEFAULT '',
    operating_system VARCHAR(50) DEFAULT '',
    architecture VARCHAR(20) DEFAULT '',
    agent_version VARCHAR(50) DEFAULT '',
    public_ipv4 INET,
    public_ipv6 INET,
    private_addresses TEXT[] DEFAULT '{}',
    endpoint VARCHAR(255) DEFAULT '',
    listen_port INTEGER DEFAULT 51820,
    wireguard_public_key VARCHAR(64) DEFAULT '',
    wireguard_preshared_key_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    tunnel_ipv4 INET,
    tunnel_ipv6 INET,
    endpoint_override VARCHAR(255) DEFAULT '',
    is_hub BOOLEAN NOT NULL DEFAULT FALSE,
    is_relay BOOLEAN NOT NULL DEFAULT FALSE,
    supports_forwarding BOOLEAN NOT NULL DEFAULT FALSE,
    supports_nftables BOOLEAN NOT NULL DEFAULT FALSE,
    supports_ipv4 BOOLEAN NOT NULL DEFAULT TRUE,
    supports_ipv6 BOOLEAN NOT NULL DEFAULT FALSE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    status VARCHAR(30) NOT NULL DEFAULT 'PENDING',
    last_heartbeat_at TIMESTAMPTZ,
    last_config_version BIGINT DEFAULT 0,
    max_peers INTEGER DEFAULT 100,
    tags TEXT[] DEFAULT '{}',
    metadata JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Peers
-- ============================================================
CREATE TABLE peers (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    source_node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    source_public_key VARCHAR(64) DEFAULT '',
    target_public_key VARCHAR(64) DEFAULT '',
    allowed_ips TEXT[] DEFAULT '{}',
    endpoint VARCHAR(255) DEFAULT '',
    persistent_keepalive INTEGER NOT NULL DEFAULT 25,
    preshared_key_encrypted TEXT DEFAULT '',
    connection_mode VARCHAR(20) NOT NULL DEFAULT 'DIRECT',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    config_version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(source_node_id, target_node_id)
);

-- ============================================================
-- Routes
-- ============================================================
CREATE TABLE routes (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    destination_cidr CIDR NOT NULL,
    next_hop_node_id UUID REFERENCES nodes(id) ON DELETE CASCADE,
    source_site_id UUID REFERENCES sites(id) ON DELETE SET NULL,
    metric INTEGER NOT NULL DEFAULT 100,
    route_type VARCHAR(20) NOT NULL DEFAULT 'STATIC',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Node Groups
-- ============================================================
CREATE TABLE node_groups (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    description TEXT DEFAULT '',
    color VARCHAR(7) DEFAULT '#3B82F6',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, network_id, name)
);

CREATE TABLE node_group_members (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    group_id UUID NOT NULL REFERENCES node_groups(id) ON DELETE CASCADE,
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(group_id, node_id)
);

-- ============================================================
-- ACL Policies
-- ============================================================
CREATE TABLE acl_policies (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    description TEXT DEFAULT '',
    priority INTEGER NOT NULL DEFAULT 100,
    source_group_id UUID REFERENCES node_groups(id) ON DELETE CASCADE,
    destination_group_id UUID REFERENCES node_groups(id) ON DELETE CASCADE,
    source_node_id UUID REFERENCES nodes(id) ON DELETE CASCADE,
    destination_node_id UUID REFERENCES nodes(id) ON DELETE CASCADE,
    protocol VARCHAR(10) NOT NULL DEFAULT 'ANY',
    source_ports TEXT[] DEFAULT '{}',
    destination_ports TEXT[] DEFAULT '{}',
    action VARCHAR(10) NOT NULL DEFAULT 'DENY',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- IP Pools and Allocations
-- ============================================================
CREATE TABLE ip_pools (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    cidr CIDR NOT NULL,
    gateway INET,
    reserved_addresses INET[] DEFAULT '{}',
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE ip_allocations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID NOT NULL REFERENCES networks(id) ON DELETE CASCADE,
    pool_id UUID NOT NULL REFERENCES ip_pools(id) ON DELETE CASCADE,
    node_id UUID REFERENCES nodes(id) ON DELETE CASCADE,
    address INET NOT NULL,
    address_family SMALLINT NOT NULL DEFAULT 4,
    status VARCHAR(20) NOT NULL DEFAULT 'ALLOCATED',
    allocated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    released_at TIMESTAMPTZ,
    UNIQUE(network_id, address, address_family)
);

-- ============================================================
-- Config Versions
-- ============================================================
CREATE TABLE config_versions (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    version BIGINT NOT NULL,
    config_hash VARCHAR(64) NOT NULL,
    config_payload JSONB NOT NULL,
    signature VARCHAR(128) DEFAULT '',
    status VARCHAR(30) NOT NULL DEFAULT 'PENDING',
    error_message TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    applied_at TIMESTAMPTZ,
    UNIQUE(node_id, version)
);

-- ============================================================
-- Node Heartbeats
-- ============================================================
CREATE TABLE node_heartbeats (
    id BIGSERIAL PRIMARY KEY,
    tenant_id UUID NOT NULL,
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    public_ip INET,
    cpu_usage REAL DEFAULT 0,
    memory_usage REAL DEFAULT 0,
    load_avg REAL DEFAULT 0,
    agent_version VARCHAR(50) DEFAULT '',
    config_version BIGINT DEFAULT 0,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Node Metrics (time series)
-- ============================================================
CREATE TABLE node_metrics (
    id BIGSERIAL PRIMARY KEY,
    tenant_id UUID NOT NULL,
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    cpu_usage REAL DEFAULT 0,
    memory_usage REAL DEFAULT 0,
    load_avg REAL DEFAULT 0,
    rx_bytes BIGINT DEFAULT 0,
    tx_bytes BIGINT DEFAULT 0,
    rx_rate REAL DEFAULT 0,
    tx_rate REAL DEFAULT 0,
    peer_count INTEGER DEFAULT 0,
    active_peers INTEGER DEFAULT 0,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_node_metrics_time ON node_metrics(node_id, recorded_at DESC);

-- ============================================================
-- Peer Metrics (time series)
-- ============================================================
CREATE TABLE peer_metrics (
    id BIGSERIAL PRIMARY KEY,
    tenant_id UUID NOT NULL,
    peer_id UUID NOT NULL REFERENCES peers(id) ON DELETE CASCADE,
    source_node_id UUID NOT NULL,
    target_node_id UUID NOT NULL,
    latest_handshake_at TIMESTAMPTZ,
    rx_bytes BIGINT DEFAULT 0,
    tx_bytes BIGINT DEFAULT 0,
    endpoint VARCHAR(255) DEFAULT '',
    estimated_rtt REAL DEFAULT 0,
    packet_loss REAL DEFAULT 0,
    status VARCHAR(30) DEFAULT 'UNKNOWN',
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_peer_metrics_time ON peer_metrics(peer_id, recorded_at DESC);

-- ============================================================
-- Alerts
-- ============================================================
CREATE TABLE alerts (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    node_id UUID REFERENCES nodes(id) ON DELETE CASCADE,
    peer_id UUID REFERENCES peers(id) ON DELETE CASCADE,
    network_id UUID REFERENCES networks(id) ON DELETE CASCADE,
    type VARCHAR(50) NOT NULL,
    severity VARCHAR(20) NOT NULL DEFAULT 'warning',
    title VARCHAR(255) NOT NULL,
    message TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'firing',
    fingerprint VARCHAR(64) NOT NULL,
    acknowledged_by UUID REFERENCES users(id),
    acknowledged_at TIMESTAMPTZ,
    silenced_until TIMESTAMPTZ,
    fired_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_alerts_status ON alerts(tenant_id, status);

-- ============================================================
-- Notification Channels
-- ============================================================
CREATE TABLE notification_channels (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(30) NOT NULL DEFAULT 'webhook',
    config JSONB NOT NULL DEFAULT '{}',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Enrollment Tokens
-- ============================================================
CREATE TABLE enrollment_tokens (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    network_id UUID REFERENCES networks(id) ON DELETE CASCADE,
    site_id UUID REFERENCES sites(id) ON DELETE SET NULL,
    node_name VARCHAR(255),
    token_hash VARCHAR(255) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used BOOLEAN NOT NULL DEFAULT FALSE,
    used_at TIMESTAMPTZ,
    used_by_node_id UUID REFERENCES nodes(id) ON DELETE SET NULL,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Node Tokens (long-term authentication)
-- ============================================================
CREATE TABLE node_tokens (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    node_id UUID NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    token_hash VARCHAR(255) NOT NULL UNIQUE,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    rotated_from UUID REFERENCES node_tokens(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_node_tokens_node ON node_tokens(node_id);

-- ============================================================
-- Audit Logs
-- ============================================================
CREATE TABLE audit_logs (
    id BIGSERIAL PRIMARY KEY,
    tenant_id UUID NOT NULL,
    user_id UUID,
    node_id UUID,
    action VARCHAR(100) NOT NULL,
    resource_type VARCHAR(50) NOT NULL,
    resource_id VARCHAR(255),
    details JSONB DEFAULT '{}',
    ip_address INET,
    user_agent TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_tenant ON audit_logs(tenant_id, created_at DESC);
CREATE INDEX idx_audit_logs_action ON audit_logs(action);

-- ============================================================
-- System Settings
-- ============================================================
CREATE TABLE system_settings (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    key VARCHAR(255) NOT NULL UNIQUE,
    value JSONB NOT NULL,
    description TEXT DEFAULT '',
    category VARCHAR(50) DEFAULT 'general',
    updated_by UUID,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- Nonces (for replay attack prevention)
-- ============================================================
CREATE TABLE agent_nonces (
    id BIGSERIAL PRIMARY KEY,
    node_id UUID NOT NULL,
    nonce VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(node_id, nonce)
);
CREATE INDEX idx_agent_nonces_time ON agent_nonces(created_at);

-- ============================================================
-- Indexes
-- ============================================================
CREATE INDEX idx_users_tenant ON users(tenant_id);
CREATE INDEX idx_networks_tenant ON networks(tenant_id);
CREATE INDEX idx_sites_tenant ON sites(tenant_id, network_id);
CREATE INDEX idx_sites_network ON sites(network_id);
CREATE INDEX idx_nodes_tenant ON nodes(tenant_id, network_id);
CREATE INDEX idx_nodes_network ON nodes(network_id);
CREATE INDEX idx_nodes_status ON nodes(status);
CREATE INDEX idx_nodes_public_key ON nodes(wireguard_public_key);
CREATE INDEX idx_peers_network ON peers(network_id);
CREATE INDEX idx_peers_source ON peers(source_node_id);
CREATE INDEX idx_peers_target ON peers(target_node_id);
CREATE INDEX idx_routes_network ON routes(network_id);
CREATE INDEX idx_config_versions_node ON config_versions(node_id, version DESC);
CREATE INDEX idx_node_heartbeats_node ON node_heartbeats(node_id, received_at DESC);
CREATE INDEX idx_enrollment_tokens_hash ON enrollment_tokens(token_hash);

-- ============================================================
-- updated_at trigger
-- ============================================================
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER update_tenants_updated_at BEFORE UPDATE ON tenants FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_users_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_networks_updated_at BEFORE UPDATE ON networks FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_sites_updated_at BEFORE UPDATE ON sites FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_nodes_updated_at BEFORE UPDATE ON nodes FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_peers_updated_at BEFORE UPDATE ON peers FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_routes_updated_at BEFORE UPDATE ON routes FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_acl_policies_updated_at BEFORE UPDATE ON acl_policies BEFORE UPDATE ON acl_policies FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_node_groups_updated_at BEFORE UPDATE ON node_groups FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_notification_channels_updated_at BEFORE UPDATE ON notification_channels FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_alerts_updated_at BEFORE UPDATE ON alerts FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
CREATE TRIGGER update_system_settings_updated_at BEFORE UPDATE ON system_settings FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- ============================================================
-- Seed: default tenant and admin user
-- ============================================================
INSERT INTO tenants (name, slug, status, plan, node_quota, network_quota)
VALUES ('Default Tenant', 'default', 'active', 'enterprise', 1000, 100);

-- Default admin: admin@wiremesh.local / admin (must change on first login)
INSERT INTO users (tenant_id, email, password_hash, name, role, status)
SELECT id, 'admin@wiremesh.local',
    '$argon2id$v=19$m=65536,t=3,p=4$d2lyZW1lc2hkZWZhdWx0$fx/8tTr5v5Kv5GQ8ZUiG3pUqzL9MjS3yJjP8VWn0p+k',
    'Administrator', 'SUPER_ADMIN', 'active'
FROM tenants WHERE slug = 'default';
