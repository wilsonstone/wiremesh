package orchestrator

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/wiremesh/shared/models"
)

// Orchestrator manages WireGuard peer relationships based on network topology
type Orchestrator struct {
	db          *sql.DB
	fullMeshMax int
}

// New creates a new Orchestrator
func New(db *sql.DB, fullMeshMax int) *Orchestrator {
	return &Orchestrator{
		db:          db,
		fullMeshMax: fullMeshMax,
	}
}

// NetworkNode holds a node with its tunnel IP and site info for orchestration
type NetworkNode struct {
	NodeID        string
	TunnelIPv4    string
	TunnelIPv6    string
	PublicKey     string
	Endpoint      string
	ListenPort    int
	IsHub         bool
	IsRelay       bool
	SiteID        string
	LocalCIDRs    []string
	Enabled       bool
	NodeName      string
}

// GeneratePeers creates peer relationships for all nodes in a network based on topology
func (o *Orchestrator) GeneratePeers(ctx context.Context, tenantID, networkID string) error {
	// Get network topology type
	var topologyType string
	err := o.db.QueryRowContext(ctx,
		`SELECT topology_type FROM networks WHERE id = $1 AND tenant_id = $2`,
		networkID, tenantID).Scan(&topologyType)
	if err != nil {
		return fmt.Errorf("failed to get network topology: %w", err)
	}

	// Get all enabled nodes in the network
	nodes, err := o.getNetworkNodes(ctx, networkID)
	if err != nil {
		return fmt.Errorf("failed to get network nodes: %w", err)
	}

	if len(nodes) == 0 {
		return nil
	}

	// Delete existing peers for this network
	_, err = o.db.ExecContext(ctx,
		`DELETE FROM peers WHERE network_id = $1 AND tenant_id = $2`,
		networkID, tenantID)
	if err != nil {
		return fmt.Errorf("failed to delete existing peers: %w", err)
	}

	switch topologyType {
	case string(models.TopologyHubSpoke):
		return o.generateHubSpokePeers(ctx, tenantID, networkID, nodes)
	case string(models.TopologyFullMesh):
		return o.generateFullMeshPeers(ctx, tenantID, networkID, nodes)
	case string(models.TopologyPartialMesh):
		return o.generatePartialMeshPeers(ctx, tenantID, networkID, nodes)
	default:
		return fmt.Errorf("unknown topology type: %s", topologyType)
	}
}

func (o *Orchestrator) generateHubSpokePeers(ctx context.Context, tenantID, networkID string, nodes []NetworkNode) error {
	// Find hub nodes
	var hubs []NetworkNode
	var spokes []NetworkNode
	for _, n := range nodes {
		if n.IsHub {
			hubs = append(hubs, n)
		} else {
			spokes = append(spokes, n)
		}
	}

	if len(hubs) == 0 {
		return fmt.Errorf("hub-spoke topology requires at least one hub node")
	}

	hub := hubs[0] // Use first hub

	// For each spoke, create bidirectional peer with hub
	for _, spoke := range spokes {
		if !spoke.Enabled {
			continue
		}

		// Spoke -> Hub
		// Spoke's allowed IPs for hub: hub tunnel IP + hub site CIDRs
		hubAllowedIPs := []string{hub.TunnelIPv4}
		if len(hub.LocalCIDRs) > 0 {
			hubAllowedIPs = append(hubAllowedIPs, hub.LocalCIDRs...)
		}

		// Also include other spoke CIDRs if hub routes between them
		for _, other := range spokes {
			if other.NodeID == spoke.NodeID {
				continue
			}
			if len(other.LocalCIDRs) > 0 {
				hubAllowedIPs = append(hubAllowedIPs, other.LocalCIDRs...)
			}
			hubAllowedIPs = append(hubAllowedIPs, other.TunnelIPv4)
		}

		hubEndpoint := fmt.Sprintf("%s:%d", hub.Endpoint, hub.ListenPort)
		if hub.Endpoint == "" {
			hubEndpoint = fmt.Sprintf(":%d", hub.ListenPort)
		}

		if err := o.createPeer(ctx, tenantID, networkID, spoke, hub, hubAllowedIPs, hubEndpoint, 25); err != nil {
			return fmt.Errorf("failed to create spoke->hub peer: %w", err)
		}

		// Hub -> Spoke
		// Hub's allowed IPs for spoke: spoke tunnel IP + spoke site CIDRs
		spokeAllowedIPs := []string{spoke.TunnelIPv4}
		if len(spoke.LocalCIDRs) > 0 {
			spokeAllowedIPs = append(spokeAllowedIPs, spoke.LocalCIDRs...)
		}

		// Hub may not need an endpoint if it's behind NAT
		var spokeEndpoint string
		if spoke.Endpoint != "" {
			spokeEndpoint = fmt.Sprintf("%s:%d", spoke.Endpoint, spoke.ListenPort)
		} else {
			spokeEndpoint = fmt.Sprintf(":%d", spoke.ListenPort)
		}

		if err := o.createPeer(ctx, tenantID, networkID, hub, spoke, spokeAllowedIPs, spokeEndpoint, 25); err != nil {
			return fmt.Errorf("failed to create hub->spoke peer: %w", err)
		}
	}

	return nil
}

func (o *Orchestrator) generateFullMeshPeers(ctx context.Context, tenantID, networkID string, nodes []NetworkNode) error {
	n := len(nodes)
	peerCount := n * (n - 1)
	if peerCount/2 > o.fullMeshMax {
		return fmt.Errorf("full mesh with %d nodes would create %d peer connections, exceeding limit of %d. Consider using Hub-Spoke topology", n, peerCount/2, o.fullMeshMax)
	}

	for i, source := range nodes {
		if !source.Enabled {
			continue
		}
		for j, target := range nodes {
			if i >= j {
				continue
			}
			if !target.Enabled {
				continue
			}

			// source -> target
			targetAllowed := []string{target.TunnelIPv4}
			if len(target.LocalCIDRs) > 0 {
				targetAllowed = append(targetAllowed, target.LocalCIDRs...)
			}
			targetEndpoint := fmt.Sprintf("%s:%d", target.Endpoint, target.ListenPort)
			if target.Endpoint == "" {
				targetEndpoint = fmt.Sprintf(":%d", target.ListenPort)
			}

			if err := o.createPeer(ctx, tenantID, networkID, source, target, targetAllowed, targetEndpoint, 25); err != nil {
				return fmt.Errorf("failed to create mesh peer: %w", err)
			}

			// target -> source
			sourceAllowed := []string{source.TunnelIPv4}
			if len(source.LocalCIDRs) > 0 {
				sourceAllowed = append(sourceAllowed, source.LocalCIDRs...)
			}
			sourceEndpoint := fmt.Sprintf("%s:%d", source.Endpoint, source.ListenPort)
			if source.Endpoint == "" {
				sourceEndpoint = fmt.Sprintf(":%d", source.ListenPort)
			}

			if err := o.createPeer(ctx, tenantID, networkID, target, source, sourceAllowed, sourceEndpoint, 25); err != nil {
				return fmt.Errorf("failed to create mesh peer: %w", err)
			}
		}
	}

	return nil
}

func (o *Orchestrator) generatePartialMeshPeers(ctx context.Context, tenantID, networkID string, nodes []NetworkNode) error {
	// Partial mesh: use hub-spoke as base, then add direct connections for specified pairs
	// For MVP, fall back to full mesh behavior with the max node check
	return o.generateFullMeshPeers(ctx, tenantID, networkID, nodes)
}

func (o *Orchestrator) createPeer(ctx context.Context, tenantID, networkID string, source, target NetworkNode, allowedIPs []string, endpoint string, keepalive int) error {
	// Convert allowed IPs slice to PostgreSQL array format
	allowedIPsStr := pgArray(allowedIPs)

	_, err := o.db.ExecContext(ctx, `
		INSERT INTO peers (tenant_id, network_id, source_node_id, target_node_id,
			source_public_key, target_public_key, allowed_ips, endpoint,
			persistent_keepalive, connection_mode, enabled, config_version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'DIRECT', true, 1)
		ON CONFLICT (source_node_id, target_node_id) DO UPDATE SET
			allowed_ips = EXCLUDED.allowed_ips,
			endpoint = EXCLUDED.endpoint,
			persistent_keepalive = EXCLUDED.persistent_keepalive,
			source_public_key = EXCLUDED.source_public_key,
			target_public_key = EXCLUDED.target_public_key,
			updated_at = NOW()
	`,
		tenantID, networkID, source.NodeID, target.NodeID,
		source.PublicKey, target.PublicKey, allowedIPsStr, endpoint, keepalive)

	return err
}

func (o *Orchestrator) getNetworkNodes(ctx context.Context, networkID string) ([]NetworkNode, error) {
	rows, err := o.db.QueryContext(ctx, `
		SELECT id, COALESCE(tunnel_ipv4::text, ''), COALESCE(tunnel_ipv6::text, ''),
			wireguard_public_key, endpoint, COALESCE(listen_port, 51820),
			is_hub, is_relay, COALESCE(site_id::text, ''), private_addresses,
			enabled, COALESCE((SELECT local_cidrs FROM sites WHERE id = nodes.site_id), '{}')
		FROM nodes WHERE network_id = $1
	`, networkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var nodes []NetworkNode
	for rows.Next() {
		var n NetworkNode
		var privateAddrs, localCIDRs []string
		var endpoint sql.NullString
		err := rows.Scan(
			&n.NodeID, &n.TunnelIPv4, &n.TunnelIPv6,
			&n.PublicKey, &endpoint, &n.ListenPort,
			&n.IsHub, &n.IsRelay, &n.SiteID, &privateAddrs,
			&n.Enabled, &localCIDRs)
		if err != nil {
			return nil, fmt.Errorf("failed to scan node: %w", err)
		}
		if endpoint.Valid {
			n.Endpoint = endpoint.String
		}
		if localCIDRs == nil {
			localCIDRs = []string{}
		}
		n.LocalCIDRs = localCIDRs
		// Extract site CIDRs - we'll need to query separately for proper handling
		nodes = append(nodes, n)
	}

	// Get site local CIDRs for each node
	for i := range nodes {
		if nodes[i].SiteID != "" {
			var cidrs []string
			err := o.db.QueryRowContext(ctx,
				`SELECT local_cidrs FROM sites WHERE id = $1`,
				nodes[i].SiteID).Scan(&cidrs)
			if err == nil && cidrs != nil {
				nodes[i].LocalCIDRs = cidrs
			}
		}
	}

	return nodes, nil
}

// BumpConfigVersion increments the config version for all nodes in a network
func (o *Orchestrator) BumpConfigVersion(ctx context.Context, networkID string) error {
	_, err := o.db.ExecContext(ctx,
		`UPDATE nodes SET updated_at = NOW() WHERE network_id = $1`, networkID)
	return err
}

// pgArray converts a string slice to PostgreSQL array literal
func pgArray(items []string) string {
	if len(items) == 0 {
		return "{}"
	}
	escaped := make([]string, len(items))
	for i, item := range items {
		escaped[i] = strings.ReplaceAll(item, `"`, `\"`)
	}
	return "{" + strings.Join(escaped, ",") + "}"
}

// timeNow returns current time (for testability)
func timeNow() time.Time {
	return time.Now()
}
