// Package models contains shared data models used by both the control plane and agent.
package models

import "time"

// NodeStatus represents the current status of a node
type NodeStatus string

const (
	NodeStatusPending     NodeStatus = "PENDING"
	NodeStatusOnline      NodeStatus = "ONLINE"
	NodeStatusOffline     NodeStatus = "OFFLINE"
	NodeStatusDegraded    NodeStatus = "DEGRADED"
	NodeStatusConfigError NodeStatus = "CONFIG_ERROR"
	NodeStatusAuthError   NodeStatus = "AUTH_ERROR"
	NodeStatusNoHandshake NodeStatus = "NO_HANDSHAKE"
	NodeStatusRelayed     NodeStatus = "RELAYED"
)

// TopologyType represents the network topology type
type TopologyType string

const (
	TopologyHubSpoke   TopologyType = "HUB_SPOKE"
	TopologyFullMesh   TopologyType = "FULL_MESH"
	TopologyPartialMesh TopologyType = "PARTIAL_MESH"
)

// NodeType represents the type of a node
type NodeType string

const (
	NodeTypeGateway NodeType = "GATEWAY"
	NodeTypeServer  NodeType = "SERVER"
	NodeTypeClient  NodeType = "CLIENT"
	NodeTypeHub     NodeType = "HUB"
	NodeTypeRelay   NodeType = "RELAY"
)

// SiteType represents the type of a site
type SiteType string

const (
	SiteTypeHeadquarters SiteType = "HEADQUARTERS"
	SiteTypeBranch       SiteType = "BRANCH"
	SiteTypeCloud        SiteType = "CLOUD"
	SiteTypeDataCenter   SiteType = "DATA_CENTER"
	SiteTypeHomeOffice   SiteType = "HOME_OFFICE"
	SiteTypeEdge         SiteType = "EDGE"
)

// UserRole represents user roles
type UserRole string

const (
	RoleSuperAdmin    UserRole = "SUPER_ADMIN"
	RoleTenantAdmin   UserRole = "TENANT_ADMIN"
	RoleNetworkAdmin  UserRole = "NETWORK_ADMIN"
	RoleOperator       UserRole = "OPERATOR"
	RoleReadOnly       UserRole = "READ_ONLY"
)

// ConnectionMode represents peer connection mode
type ConnectionMode string

const (
	ConnectionDirect ConnectionMode = "DIRECT"
	ConnectionRelay ConnectionMode = "RELAY"
)

// RouteType represents the type of route
type RouteType string

const (
	RouteConnected RouteType = "CONNECTED"
	RouteStatic    RouteType = "STATIC"
	RouteDefault   RouteType = "DEFAULT"
	RouteExitNode  RouteType = "EXIT_NODE"
	RouteFailover  RouteType = "FAILOVER"
)

// ACLAction represents ACL policy action
type ACLAction string

const (
	ACLAllow ACLAction = "ALLOW"
	ACLDeny  ACLAction = "DENY"
)

// ConfigVersionStatus represents the status of a config version
type ConfigVersionStatus string

const (
	ConfigStatusPending  ConfigVersionStatus = "PENDING"
	ConfigStatusApplied  ConfigVersionStatus = "APPLIED"
	ConfigStatusFailed   ConfigVersionStatus = "FAILED"
	ConfigStatusRollback ConfigVersionStatus = "ROLLBACK"
)

// Base model with common fields
type Base struct {
	ID        string    `json:"id" db:"id"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

// Tenant represents a tenant/organization
type Tenant struct {
	Base
	Name          string `json:"name" db:"name"`
	Slug          string `json:"slug" db:"slug"`
	Status        string `json:"status" db:"status"`
	Plan          string `json:"plan" db:"plan"`
	NodeQuota     int    `json:"node_quota" db:"node_quota"`
	NetworkQuota  int    `json:"network_quota" db:"network_quota"`
}

// User represents an authenticated user
type User struct {
	Base
	TenantID    string  `json:"tenant_id" db:"tenant_id"`
	Email       string  `json:"email" db:"email"`
	PasswordHash string `json:"-" db:"password_hash"`
	Name        string  `json:"name" db:"name"`
	Role        string  `json:"role" db:"role"`
	Status      string  `json:"status" db:"status"`
	TOTPEnabled bool    `json:"totp_enabled" db:"totp_enabled"`
	LastLoginAt *time.Time `json:"last_login_at" db:"last_login_at"`
}

// Network represents a logical networking instance
type Network struct {
	Base
	TenantID         string       `json:"tenant_id" db:"tenant_id"`
	Name             string       `json:"name" db:"name"`
	Description      string       `json:"description" db:"description"`
	TopologyType     string       `json:"topology_type" db:"topology_type"`
	TunnelCIDRv4     string       `json:"tunnel_cidr_ipv4" db:"tunnel_cidr_ipv4"`
	TunnelCIDRv6     string       `json:"tunnel_cidr_ipv6,omitempty" db:"tunnel_cidr_ipv6"`
	MTU              int          `json:"mtu" db:"mtu"`
	ListenPort       int          `json:"listen_port" db:"listen_port"`
	DNSServers       []string     `json:"dns_servers" db:"dns_servers"`
	Enabled          bool         `json:"enabled" db:"enabled"`
}

// Site represents a physical or logical site
type Site struct {
	Base
	TenantID    string   `json:"tenant_id" db:"tenant_id"`
	NetworkID   string   `json:"network_id" db:"network_id"`
	Name        string   `json:"name" db:"name"`
	Country     string   `json:"country" db:"country"`
	Province    string   `json:"province" db:"province"`
	City        string   `json:"city" db:"city"`
	Address     string   `json:"address" db:"address"`
	SiteType    string   `json:"site_type" db:"site_type"`
	LocalCIDRs  []string `json:"local_cidrs" db:"local_cidrs"`
	PublicIP    string   `json:"public_ip,omitempty" db:"public_ip"`
	ISP         string   `json:"isp,omitempty" db:"isp"`
	ASN         string   `json:"asn,omitempty" db:"asn"`
	Latitude    float64  `json:"latitude,omitempty" db:"latitude"`
	Longitude   float64  `json:"longitude,omitempty" db:"longitude"`
}

// Node represents a node running the agent
type Node struct {
	Base
	TenantID                string   `json:"tenant_id" db:"tenant_id"`
	NetworkID               string   `json:"network_id" db:"network_id"`
	SiteID                  string   `json:"site_id,omitempty" db:"site_id"`
	Name                    string   `json:"name" db:"name"`
	NodeType                string   `json:"node_type" db:"node_type"`
	Hostname                string   `json:"hostname" db:"hostname"`
	OS                      string   `json:"operating_system" db:"operating_system"`
	Arch                    string   `json:"architecture" db:"architecture"`
	AgentVersion            string   `json:"agent_version" db:"agent_version"`
	PublicIPv4              string   `json:"public_ipv4,omitempty" db:"public_ipv4"`
	PublicIPv6              string   `json:"public_ipv6,omitempty" db:"public_ipv6"`
	PrivateAddresses        []string `json:"private_addresses" db:"private_addresses"`
	Endpoint                string   `json:"endpoint" db:"endpoint"`
	ListenPort              int      `json:"listen_port" db:"listen_port"`
	WireGuardPublicKey      string   `json:"wireguard_public_key" db:"wireguard_public_key"`
	PresharedKeyEnabled     bool     `json:"wireguard_preshared_key_enabled" db:"wireguard_preshared_key_enabled"`
	TunnelIPv4              string   `json:"tunnel_ipv4,omitempty" db:"tunnel_ipv4"`
	TunnelIPv6              string   `json:"tunnel_ipv6,omitempty" db:"tunnel_ipv6"`
	EndpointOverride        string   `json:"endpoint_override,omitempty" db:"endpoint_override"`
	IsHub                   bool     `json:"is_hub" db:"is_hub"`
	IsRelay                 bool     `json:"is_relay" db:"is_relay"`
	SupportsForwarding      bool     `json:"supports_forwarding" db:"supports_forwarding"`
	SupportsNftables        bool     `json:"supports_nftables" db:"supports_nftables"`
	Enabled                 bool     `json:"enabled" db:"enabled"`
	Status                  string   `json:"status" db:"status"`
	LastHeartbeatAt         *time.Time `json:"last_heartbeat_at,omitempty" db:"last_heartbeat_at"`
	LastConfigVersion       int64    `json:"last_config_version" db:"last_config_version"`
	MaxPeers                int      `json:"max_peers" db:"max_peers"`
	Tags                    []string `json:"tags" db:"tags"`
}

// Peer represents a WireGuard peer relationship
type Peer struct {
	Base
	TenantID             string   `json:"tenant_id" db:"tenant_id"`
	NetworkID            string   `json:"network_id" db:"network_id"`
	SourceNodeID         string   `json:"source_node_id" db:"source_node_id"`
	TargetNodeID         string   `json:"target_node_id" db:"target_node_id"`
	SourcePublicKey      string   `json:"source_public_key,omitempty" db:"source_public_key"`
	TargetPublicKey      string   `json:"target_public_key,omitempty" db:"target_public_key"`
	AllowedIPs           []string `json:"allowed_ips" db:"allowed_ips"`
	Endpoint             string   `json:"endpoint,omitempty" db:"endpoint"`
	PersistentKeepalive  int      `json:"persistent_keepalive" db:"persistent_keepalive"`
	ConnectionMode       string   `json:"connection_mode" db:"connection_mode"`
	Enabled              bool     `json:"enabled" db:"enabled"`
	ConfigVersion        int64    `json:"config_version" db:"config_version"`
}

// Route represents a network route
type Route struct {
	Base
	TenantID         string `json:"tenant_id" db:"tenant_id"`
	NetworkID        string `json:"network_id" db:"network_id"`
	DestinationCIDR  string `json:"destination_cidr" db:"destination_cidr"`
	NextHopNodeID    string `json:"next_hop_node_id,omitempty" db:"next_hop_node_id"`
	SourceSiteID     string `json:"source_site_id,omitempty" db:"source_site_id"`
	Metric           int    `json:"metric" db:"metric"`
	RouteType        string `json:"route_type" db:"route_type"`
	Enabled          bool   `json:"enabled" db:"enabled"`
	Description      string `json:"description" db:"description"`
}

// ACLPolicy represents an access control policy
type ACLPolicy struct {
	Base
	TenantID            string   `json:"tenant_id" db:"tenant_id"`
	NetworkID           string   `json:"network_id" db:"network_id"`
	Name                string   `json:"name" db:"name"`
	Description         string   `json:"description" db:"description"`
	Priority            int      `json:"priority" db:"priority"`
	SourceGroupID       string   `json:"source_group_id,omitempty" db:"source_group_id"`
	DestinationGroupID  string   `json:"destination_group_id,omitempty" db:"destination_group_id"`
	SourceNodeID        string   `json:"source_node_id,omitempty" db:"source_node_id"`
	DestinationNodeID   string   `json:"destination_node_id,omitempty" db:"destination_node_id"`
	Protocol            string   `json:"protocol" db:"protocol"`
	SourcePorts         []string `json:"source_ports" db:"source_ports"`
	DestinationPorts    []string `json:"destination_ports" db:"destination_ports"`
	Action              string   `json:"action" db:"action"`
	Enabled             bool     `json:"enabled" db:"enabled"`
}

// NodeGroup represents a group of nodes
type NodeGroup struct {
	Base
	TenantID    string `json:"tenant_id" db:"tenant_id"`
	NetworkID   string `json:"network_id" db:"network_id"`
	Name        string `json:"name" db:"name"`
	Description string `json:"description" db:"description"`
	Color       string `json:"color" db:"color"`
}

// ConfigVersion represents a versioned node configuration
type ConfigVersion struct {
	ID            string    `json:"id" db:"id"`
	TenantID      string    `json:"tenant_id" db:"tenant_id"`
	NodeID        string    `json:"node_id" db:"node_id"`
	Version       int64     `json:"version" db:"version"`
	ConfigHash    string    `json:"config_hash" db:"config_hash"`
	ConfigPayload string    `json:"config_payload" db:"config_payload"`
	Signature     string    `json:"signature,omitempty" db:"signature"`
	Status        string    `json:"status" db:"status"`
	ErrorMessage  string    `json:"error_message,omitempty" db:"error_message"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
	AppliedAt     *time.Time `json:"applied_at,omitempty" db:"applied_at"`
}

// EnrollmentToken represents a one-time enrollment token
type EnrollmentToken struct {
	ID         string     `json:"id" db:"id"`
	TenantID   string     `json:"tenant_id" db:"tenant_id"`
	NetworkID  string     `json:"network_id,omitempty" db:"network_id"`
	SiteID     string     `json:"site_id,omitempty" db:"site_id"`
	NodeName   string     `json:"node_name,omitempty" db:"node_name"`
	TokenHash  string     `json:"-" db:"token_hash"`
	ExpiresAt  time.Time  `json:"expires_at" db:"expires_at"`
	Used       bool       `json:"used" db:"used"`
	UsedAt     *time.Time `json:"used_at,omitempty" db:"used_at"`
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
}

// Alert represents an alert
type Alert struct {
	ID             string     `json:"id" db:"id"`
	TenantID       string     `json:"tenant_id" db:"tenant_id"`
	NodeID         string     `json:"node_id,omitempty" db:"node_id"`
	NetworkID      string     `json:"network_id,omitempty" db:"network_id"`
	Type           string     `json:"type" db:"type"`
	Severity       string     `json:"severity" db:"severity"`
	Title          string     `json:"title" db:"title"`
	Message        string     `json:"message" db:"message"`
	Status         string     `json:"status" db:"status"`
	Fingerprint    string     `json:"fingerprint" db:"fingerprint"`
	AcknowledgedBy string     `json:"acknowledged_by,omitempty" db:"acknowledged_by"`
	SilencedUntil  *time.Time `json:"silenced_until,omitempty" db:"silenced_until"`
	FiredAt        time.Time  `json:"fired_at" db:"fired_at"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty" db:"resolved_at"`
}

// AuditLog represents an audit log entry
type AuditLog struct {
	ID           int64     `json:"id" db:"id"`
	TenantID     string    `json:"tenant_id" db:"tenant_id"`
	UserID       string    `json:"user_id,omitempty" db:"user_id"`
	NodeID       string    `json:"node_id,omitempty" db:"node_id"`
	Action       string    `json:"action" db:"action"`
	ResourceType string    `json:"resource_type" db:"resource_type"`
	ResourceID   string    `json:"resource_id,omitempty" db:"resource_id"`
	Details      string    `json:"details,omitempty" db:"details"`
	IPAddress    string    `json:"ip_address,omitempty" db:"ip_address"`
	UserAgent    string    `json:"user_agent,omitempty" db:"user_agent"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}
