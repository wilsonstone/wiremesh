package orchestrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/wiremesh/control-plane/internal/security"
)

// ConfigGenerator generates WireGuard configurations for nodes
type ConfigGenerator struct {
	db           *sql.DB
	signingKey   string
}

// NewConfigGenerator creates a new config generator
func NewConfigGenerator(db *sql.DB, signingKey string) *ConfigGenerator {
	return &ConfigGenerator{
		db:         db,
		signingKey: signingKey,
	}
}

// WGConfig represents the WireGuard configuration for a node
type WGConfig struct {
	Interface  WGInterface  `json:"interface"`
	Peers      []WGPeer     `json:"peers"`
	Routes     []WGRoute    `json:"routes"`
	NftRules   []NFTRule    `json:"nft_rules"`
	Version    int64        `json:"version"`
	NetworkName string      `json:"network_name"`
}

// WGInterface represents the [Interface] section
type WGInterface struct {
	PrivateKey  string   `json:"-"` // Never sent from control plane; agent uses local key
	Address     string   `json:"address"`
	ListenPort  int      `json:"listen_port"`
	MTU         int      `json:"mtu"`
	DNS         []string `json:"dns,omitempty"`
}

// WGPeer represents a [Peer] section
type WGPeer struct {
	PublicKey           string   `json:"public_key"`
	PresharedKey        string   `json:"preshared_key,omitempty"` // Encrypted, agent decrypts
	Endpoint            string   `json:"endpoint"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive int      `json:"persistent_keepalive"`
	NodeName            string   `json:"node_name"`
}

// WGRoute represents a route to be applied on the node
type WGRoute struct {
	Destination string `json:"destination"`
	NextHop     string `json:"next_hop"`
	Metric      int    `json:"metric"`
	Type        string `json:"type"`
}

// NFTRule represents an nftables rule
type NFTRule struct {
	Table   string `json:"table"`
	Chain   string `json:"chain"`
	Rule    string `json:"rule"`
	Comment string `json:"comment"`
}

// GenerateForNode generates the complete WireGuard configuration for a node
func (g *ConfigGenerator) GenerateForNode(ctx context.Context, nodeID, tenantID string) (*WGConfig, int64, error) {
	// Get node info
	var (
		networkID      string
		nodeName       string
		tunnelIPv4     sql.NullString
		tunnelIPv6     sql.NullString
		listenPort     int
		wgPublicKey    string
		endpointOvr    sql.NullString
		isHub          bool
		supportsFwd    bool
		supportsNft    bool
	)

	err := g.db.QueryRowContext(ctx, `
		SELECT network_id, name, tunnel_ipv4, tunnel_ipv6, COALESCE(listen_port, 51820),
			wireguard_public_key, endpoint_override, is_hub, supports_forwarding, supports_nftables
		FROM nodes WHERE id = $1 AND tenant_id = $2 AND enabled = true
	`, nodeID, tenantID).Scan(
		&networkID, &nodeName, &tunnelIPv4, &tunnelIPv6, &listenPort,
		&wgPublicKey, &endpointOvr, &isHub, &supportsFwd, &supportsNft)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get node: %w", err)
	}

	// Get network info
	var (
		networkName    string
		mtu            int
		networkPort    int
		tunnelCIDR     string
		dnsServers     []string
		topologyType   string
	)
	err = g.db.QueryRowContext(ctx, `
		SELECT name, mtu, listen_port, tunnel_cidr_ipv4::text, dns_servers, topology_type
		FROM networks WHERE id = $1 AND tenant_id = $2
	`, networkID, tenantID).Scan(
		&networkName, &mtu, &networkPort, &tunnelCIDR, &dnsServers, &topologyType)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get network: %w", err)
	}

	// Build interface section
	wgAddress := ""
	if tunnelIPv4.Valid && tunnelIPv4.String != "" {
		// Strip /32 and add network mask
		ip := strings.Split(tunnelIPv4.String, "/")[0]
		_ = ip
		wgAddress = tunnelIPv4.String
	}
	if tunnelIPv6.Valid && tunnelIPv6.String != "" {
		if wgAddress != "" {
			wgAddress += "," + tunnelIPv6.String
		} else {
			wgAddress = tunnelIPv6.String
		}
	}

	config := &WGConfig{
		Interface: WGInterface{
			Address:    wgAddress,
			ListenPort: listenPort,
			MTU:        mtu,
			DNS:        dnsServers,
		},
		NetworkName: networkName,
		Version:     time.Now().Unix(),
	}

	// Get peers where this node is the source
	rows, err := g.db.QueryContext(ctx, `
		SELECT p.target_public_key, p.allowed_ips, p.endpoint,
			p.persistent_keepalive, p.preshared_key_encrypted,
			n.name as target_name, n.is_hub, n.is_relay
		FROM peers p
		JOIN nodes n ON n.id = p.target_node_id
		WHERE p.source_node_id = $1 AND p.network_id = $2 AND p.enabled = true
	`, nodeID, networkID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get peers: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var peer WGPeer
		var allowedIPs []string
		var endpoint, presharedKey sql.NullString
		var targetHub, targetRelay bool
		var targetName string
		var keepalive int

		err := rows.Scan(
			&peer.PublicKey, &allowedIPs, &endpoint,
			&keepalive, &presharedKey, &targetName, &targetHub, &targetRelay)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan peer: %w", err)
		}

		peer.AllowedIPs = allowedIPs
		if endpoint.Valid {
			peer.Endpoint = endpoint.String
		}
		peer.PersistentKeepalive = keepalive
		peer.NodeName = targetName
		if presharedKey.Valid && presharedKey.String != "" {
			// Pass encrypted PSK; agent will decrypt if it has the key
			// For MVP, PSK is optional and handled separately
		}

		config.Peers = append(config.Peers, peer)
	}

	// Get routes
	routeRows, err := g.db.QueryContext(ctx, `
		SELECT r.destination_cidr::text, n.tunnel_ipv4::text, r.metric, r.route_type
		FROM routes r
		JOIN nodes n ON n.id = r.next_hop_node_id
		WHERE r.network_id = $1 AND r.enabled = true
		AND r.next_hop_node_id != $2
	`, networkID, nodeID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get routes: %w", err)
	}
	defer routeRows.Close()

	for routeRows.Next() {
		var route WGRoute
		var dest, nextHop sql.NullString
		err := routeRows.Scan(&dest, &nextHop, &route.Metric, &route.Type)
		if err != nil {
			continue
		}
		if dest.Valid {
			route.Destination = dest.String
		}
		if nextHop.Valid {
			route.NextHop = nextHop.String
		}
		config.Routes = append(config.Routes, route)
	}

	// Get ACL rules as nftables rules (if node supports nftables)
	if supportsNft {
		nftRules, err := g.getACLRules(ctx, networkID, tenantID)
		if err == nil {
			config.NftRules = nftRules
		}
	}

	// If node is hub, add forwarding rule
	if isHub && supportsFwd {
		config.NftRules = append(config.NftRules, NFTRule{
			Table:   "inet",
			Chain:   "wiremesh",
			Rule:    "forward accept",
			Comment: "WireMesh hub forwarding",
		})
	}

	// Validate configuration
	if err := g.ValidateConfig(config); err != nil {
		return nil, 0, fmt.Errorf("config validation failed: %w", err)
	}

	// Get next config version
	var currentVersion int64
	err = g.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM config_versions WHERE node_id = $1`,
		nodeID).Scan(&currentVersion)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get current version: %w", err)
	}
	newVersion := currentVersion + 1
	config.Version = newVersion

	return config, newVersion, nil
}

// SaveConfigVersion persists a config version to the database
func (g *ConfigGenerator) SaveConfigVersion(ctx context.Context, tenantID, nodeID string, version int64, config *WGConfig) error {
	payload, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	hash := security.SignConfig(string(payload), g.signingKey+":"+nodeID)
	signature := security.SignConfig(string(payload), g.signingKey)

	_, err = g.db.ExecContext(ctx, `
		INSERT INTO config_versions (tenant_id, node_id, version, config_hash, config_payload, signature, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'PENDING')
		ON CONFLICT (node_id, version) DO UPDATE SET config_payload = EXCLUDED.config_payload, signature = EXCLUDED.signature
	`, tenantID, nodeID, version, hash, payload, signature)
	if err != nil {
		return fmt.Errorf("failed to save config version: %w", err)
	}

	// Update node's last config version
	_, err = g.db.ExecContext(ctx,
		`UPDATE nodes SET last_config_version = $1, updated_at = NOW() WHERE id = $2`,
		version, nodeID)
	return err
}

// ValidateConfig performs pre-deployment validation checks
func (g *ConfigGenerator) ValidateConfig(config *WGConfig) error {
	if config.Interface.Address == "" {
		return fmt.Errorf("interface address is empty")
	}
	if config.Interface.ListenPort < 1 || config.Interface.ListenPort > 65535 {
		return fmt.Errorf("invalid listen port: %d", config.Interface.ListenPort)
	}
	if config.Interface.MTU < 576 || config.Interface.MTU > 65535 {
		return fmt.Errorf("invalid MTU: %d", config.Interface.MTU)
	}

	// Check for AllowedIPs conflicts
	seen := make(map[string]bool)
	for _, peer := range config.Peers {
		if peer.PublicKey == "" {
			return fmt.Errorf("peer with empty public key")
		}
		for _, ip := range peer.AllowedIPs {
			if seen[ip] {
				return fmt.Errorf("duplicate AllowedIPs: %s", ip)
			}
			seen[ip] = true
		}
	}

	return nil
}

// getACLRules converts ACL policies to nftables rules
func (g *ConfigGenerator) getACLRules(ctx context.Context, networkID, tenantID string) ([]NFTRule, error) {
	rows, err := g.db.QueryContext(ctx, `
		SELECT name, protocol, source_ports, destination_ports, action, priority
		FROM acl_policies
		WHERE network_id = $1 AND tenant_id = $2 AND enabled = true
		ORDER BY priority ASC
	`, networkID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []NFTRule
	for rows.Next() {
		var name, protocol, action string
		var priority int
		var srcPorts, dstPorts []string
		err := rows.Scan(&name, &protocol, &srcPorts, &dstPorts, &action, &priority)
		if err != nil {
			continue
		}

		// Build nftables rule
		var ruleBuilder strings.Builder
		ruleBuilder.WriteString("rule")
		if protocol != "ANY" {
			ruleBuilder.WriteString(" ip protocol " + strings.ToLower(protocol))
		}
		if len(dstPorts) > 0 {
			ruleBuilder.WriteString(" th dport { " + strings.Join(dstPorts, ", ") + " }")
		}
		switch action {
		case "ALLOW":
			ruleBuilder.WriteString(" accept")
		case "DENY":
			ruleBuilder.WriteString(" drop")
		}

		rules = append(rules, NFTRule{
			Table:   "inet",
			Chain:   "wiremesh",
			Rule:    ruleBuilder.String(),
			Comment: fmt.Sprintf("WireMesh ACL: %s", name),
		})
	}

	return rules, nil
}
