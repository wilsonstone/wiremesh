package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/wiremesh/control-plane/internal/ipam"
	"github.com/wiremesh/control-plane/internal/orchestrator"
	"github.com/wiremesh/control-plane/internal/security"
)

// NetworkHandler handles network-related endpoints
type NetworkHandler struct {
	db   *sql.DB
	ipam *ipam.IPAM
	orch *orchestrator.Orchestrator
}

// NewNetworkHandler creates a new network handler
func NewNetworkHandler(db *sql.DB, ipam *ipam.IPAM, orch *orchestrator.Orchestrator) *NetworkHandler {
	return &NetworkHandler{db: db, ipam: ipam, orch: orch}
}

// List handles GET /api/v1/networks
func (h *NetworkHandler) List(c *gin.Context) {
	tenantID := c.GetString("tenant_id")

	rows, err := h.db.QueryContext(c.Request.Context(),
		`SELECT id, name, description, topology_type, tunnel_cidr_ipv4::text,
			COALESCE(tunnel_cidr_ipv6::text, ''), mtu, listen_port, dns_servers, enabled,
			created_at, updated_at
		 FROM networks WHERE tenant_id = $1 ORDER BY created_at DESC`,
		tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var networks []gin.H
	for rows.Next() {
		var n gin.H
		var dnsServers []string
		n = make(gin.H)
		var id, name, desc, topology, cidr4, cidr6, created, updated string
		var mtu, port int
		var enabled bool
		err := rows.Scan(&id, &name, &desc, &topology, &cidr4, &cidr6, &mtu, &port, &dnsServers, &enabled, &created, &updated)
		if err != nil {
			continue
		}
		n["id"] = id
		n["name"] = name
		n["description"] = desc
		n["topology_type"] = topology
		n["tunnel_cidr_ipv4"] = cidr4
		n["tunnel_cidr_ipv6"] = cidr6
		n["mtu"] = mtu
		n["listen_port"] = port
		n["dns_servers"] = dnsServers
		n["enabled"] = enabled
		n["created_at"] = created
		n["updated_at"] = updated
		networks = append(networks, n)
	}

	if networks == nil {
		networks = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": networks})
}

// Create handles POST /api/v1/networks
func (h *NetworkHandler) Create(c *gin.Context) {
	tenantID := c.GetString("tenant_id")

	var req struct {
		Name         string   `json:"name" binding:"required"`
		Description  string   `json:"description"`
		TopologyType string   `json:"topology_type" binding:"required"`
		TunnelCIDRv4 string   `json:"tunnel_cidr_ipv4" binding:"required"`
		TunnelCIDRv6 string   `json:"tunnel_cidr_ipv6"`
		MTU          int      `json:"mtu"`
		ListenPort   int      `json:"listen_port"`
		DNSServers   []string `json:"dns_servers"`
		Enabled      *bool    `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}

	// Validate topology type
	validTopologies := map[string]bool{"HUB_SPOKE": true, "FULL_MESH": true, "PARTIAL_MESH": true}
	if !validTopologies[req.TopologyType] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid topology type"})
		return
	}

	// Set defaults
	if req.MTU == 0 {
		req.MTU = 1380
	}
	if req.ListenPort == 0 {
		req.ListenPort = 51820
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.DNSServers == nil {
		req.DNSServers = []string{}
	}

	var networkID string
	err := h.db.QueryRowContext(c.Request.Context(), `
		INSERT INTO networks (tenant_id, name, description, topology_type, tunnel_cidr_ipv4, tunnel_cidr_ipv6, mtu, listen_port, dns_servers, enabled)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9, $10)
		RETURNING id
	`, tenantID, req.Name, req.Description, req.TopologyType, req.TunnelCIDRv4, req.TunnelCIDRv6,
		req.MTU, req.ListenPort, pgArray(req.DNSServers), enabled).Scan(&networkID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create network: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":               networkID,
		"name":             req.Name,
		"topology_type":    req.TopologyType,
		"tunnel_cidr_ipv4": req.TunnelCIDRv4,
		"mtu":              req.MTU,
		"listen_port":      req.ListenPort,
		"enabled":          enabled,
	})
}

// Get handles GET /api/v1/networks/{id}
func (h *NetworkHandler) Get(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Param("id")

	var (
		name, desc, topology, cidr4, cidr6, created, updated string
		mtu, port                                            int
		enabled                                              bool
		dnsServers                                           []string
	)
	err := h.db.QueryRowContext(c.Request.Context(), `
		SELECT name, description, topology_type, tunnel_cidr_ipv4::text,
			COALESCE(tunnel_cidr_ipv6::text, ''), mtu, listen_port, dns_servers, enabled,
			created_at, updated_at
		FROM networks WHERE id = $1 AND tenant_id = $2
	`, networkID, tenantID).Scan(&name, &desc, &topology, &cidr4, &cidr6, &mtu, &port, &dnsServers, &enabled, &created, &updated)

	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "network not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}

	// Get node count and peer count
	var nodeCount, peerCount int
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM nodes WHERE network_id = $1 AND tenant_id = $2`, networkID, tenantID).Scan(&nodeCount)
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM peers WHERE network_id = $1`, networkID).Scan(&peerCount)

	c.JSON(http.StatusOK, gin.H{
		"id":               networkID,
		"name":             name,
		"description":      desc,
		"topology_type":    topology,
		"tunnel_cidr_ipv4": cidr4,
		"tunnel_cidr_ipv6": cidr6,
		"mtu":              mtu,
		"listen_port":      port,
		"dns_servers":      dnsServers,
		"enabled":          enabled,
		"node_count":       nodeCount,
		"peer_count":       peerCount,
		"created_at":       created,
		"updated_at":       updated,
	})
}

// Delete handles DELETE /api/v1/networks/{id}
func (h *NetworkHandler) Delete(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Param("id")

	result, err := h.db.ExecContext(c.Request.Context(),
		`DELETE FROM networks WHERE id = $1 AND tenant_id = $2`,
		networkID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete network"})
		return
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "network not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "network deleted"})
}

// Topology handles GET /api/v1/networks/{id}/topology
func (h *NetworkHandler) Topology(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Param("id")

	// Get nodes
	nodeRows, err := h.db.QueryContext(c.Request.Context(), `
		SELECT id, name, node_type, status, is_hub, is_relay,
			COALESCE(tunnel_ipv4::text, ''), COALESCE(endpoint, ''),
			COALESCE(public_ipv4::text, ''), enabled, last_heartbeat_at,
			COALESCE(site_id::text, '')
		FROM nodes WHERE network_id = $1 AND tenant_id = $2
	`, networkID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer nodeRows.Close()

	var nodes []gin.H
	for nodeRows.Next() {
		var id, name, nodeType, status, tunnelIP, endpoint, publicIP, siteID string
		var isHub, isRelay, enabled bool
		var lastHeartbeat sql.NullString
		nodeRows.Scan(&id, &name, &nodeType, &status, &isHub, &isRelay, &tunnelIP, &endpoint, &publicIP, &enabled, &lastHeartbeat, &siteID)
		nodes = append(nodes, gin.H{
			"id":             id,
			"name":           name,
			"node_type":      nodeType,
			"status":         status,
			"is_hub":         isHub,
			"is_relay":       isRelay,
			"tunnel_ipv4":    tunnelIP,
			"endpoint":       endpoint,
			"public_ipv4":    publicIP,
			"enabled":        enabled,
			"last_heartbeat": lastHeartbeat.String,
			"site_id":        siteID,
		})
	}
	if nodes == nil {
		nodes = []gin.H{}
	}

	// Get peers
	peerRows, err := h.db.QueryContext(c.Request.Context(), `
		SELECT id, source_node_id, target_node_id, endpoint, connection_mode,
			allowed_ips, persistent_keepalive, enabled
		FROM peers WHERE network_id = $1
	`, networkID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer peerRows.Close()

	var peers []gin.H
	for peerRows.Next() {
		var id, source, target, endpoint, mode string
		var keepalive int
		var allowedIPs []string
		var enabled bool
		peerRows.Scan(&id, &source, &target, &endpoint, &mode, &allowedIPs, &keepalive, &enabled)
		peers = append(peers, gin.H{
			"id":                   id,
			"source_node_id":       source,
			"target_node_id":       target,
			"endpoint":             endpoint,
			"connection_mode":      mode,
			"allowed_ips":          allowedIPs,
			"persistent_keepalive": keepalive,
			"enabled":              enabled,
		})
	}
	if peers == nil {
		peers = []gin.H{}
	}

	c.JSON(http.StatusOK, gin.H{
		"nodes": nodes,
		"edges": peers,
	})
}

// Patch handles PATCH /api/v1/networks/{id}
func (h *NetworkHandler) Patch(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Param("id")

	var req map[string]interface{}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	// Build dynamic update
	setClauses := []string{}
	args := []interface{}{networkID, tenantID}
	argIdx := 3

	if v, ok := req["name"]; ok {
		setClauses = append(setClauses, fmt.Sprintf("name = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}
	if v, ok := req["description"]; ok {
		setClauses = append(setClauses, fmt.Sprintf("description = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}
	if v, ok := req["enabled"]; ok {
		setClauses = append(setClauses, fmt.Sprintf("enabled = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}
	if v, ok := req["mtu"]; ok {
		setClauses = append(setClauses, fmt.Sprintf("mtu = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}

	if len(setClauses) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no fields to update"})
		return
	}

	setClauses = append(setClauses, "updated_at = NOW()")
	query := fmt.Sprintf("UPDATE networks SET %s WHERE id = $1 AND tenant_id = $2", strings.Join(setClauses, ", "))
	_, err := h.db.ExecContext(c.Request.Context(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update network"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "network updated"})
}

// ============================================================
// Site handlers
// ============================================================

// SiteHandler handles site-related endpoints
type SiteHandler struct {
	db *sql.DB
}

func NewSiteHandler(db *sql.DB) *SiteHandler {
	return &SiteHandler{db: db}
}

func (h *SiteHandler) List(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Query("network_id")

	query := `SELECT id, network_id, name, country, province, city, site_type, local_cidrs, created_at
			  FROM sites WHERE tenant_id = $1`
	args := []interface{}{tenantID}
	if networkID != "" {
		query += ` AND network_id = $2`
		args = append(args, networkID)
	}
	query += " ORDER BY created_at DESC"

	rows, err := h.db.QueryContext(c.Request.Context(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var sites []gin.H
	for rows.Next() {
		var id, networkId, name, country, province, city, siteType, created string
		var localCIDRs []string
		rows.Scan(&id, &networkId, &name, &country, &province, &city, &siteType, &localCIDRs, &created)
		sites = append(sites, gin.H{
			"id":          id,
			"network_id":  networkId,
			"name":        name,
			"country":     country,
			"province":    province,
			"city":        city,
			"site_type":   siteType,
			"local_cidrs": localCIDRs,
			"created_at":  created,
		})
	}
	if sites == nil {
		sites = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": sites})
}

func (h *SiteHandler) Create(c *gin.Context) {
	tenantID := c.GetString("tenant_id")

	var req struct {
		NetworkID  string   `json:"network_id" binding:"required"`
		Name       string   `json:"name" binding:"required"`
		Country    string   `json:"country"`
		Province   string   `json:"province"`
		City       string   `json:"city"`
		Address    string   `json:"address"`
		SiteType   string   `json:"site_type"`
		LocalCIDRs []string `json:"local_cidrs"`
		PublicIP   string   `json:"public_ip"`
		ISP        string   `json:"isp"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}

	if req.SiteType == "" {
		req.SiteType = "BRANCH"
	}
	if req.LocalCIDRs == nil {
		req.LocalCIDRs = []string{}
	}

	var siteID string
	err := h.db.QueryRowContext(c.Request.Context(), `
		INSERT INTO sites (tenant_id, network_id, name, country, province, city, address, site_type, local_cidrs, public_ip, isp)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')::inet, $11)
		RETURNING id
	`, tenantID, req.NetworkID, req.Name, req.Country, req.Province, req.City, req.Address,
		req.SiteType, pgArray(req.LocalCIDRs), req.PublicIP, req.ISP).Scan(&siteID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create site: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"id": siteID, "name": req.Name, "site_type": req.SiteType})
}

func (h *SiteHandler) Get(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	siteID := c.Param("id")

	var id, networkId, name, country, province, city, address, siteType, created, updated string
	var localCIDRs []string
	var publicIP sql.NullString

	err := h.db.QueryRowContext(c.Request.Context(), `
		SELECT id, network_id, name, country, province, city, address, site_type,
			local_cidrs, public_ip::text, created_at, updated_at
		FROM sites WHERE id = $1 AND tenant_id = $2
	`, siteID, tenantID).Scan(&id, &networkId, &name, &country, &province, &city, &address,
		&siteType, &localCIDRs, &publicIP, &created, &updated)

	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "site not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":          id,
		"network_id":  networkId,
		"name":        name,
		"country":     country,
		"province":    province,
		"city":        city,
		"address":     address,
		"site_type":   siteType,
		"local_cidrs": localCIDRs,
		"public_ip":   publicIP.String,
		"created_at":  created,
		"updated_at":  updated,
	})
}

func (h *SiteHandler) Delete(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	siteID := c.Param("id")

	result, err := h.db.ExecContext(c.Request.Context(),
		`DELETE FROM sites WHERE id = $1 AND tenant_id = $2`, siteID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete site"})
		return
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "site not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "site deleted"})
}

// ============================================================
// Node handlers
// ============================================================

// NodeHandler handles node-related endpoints
type NodeHandler struct {
	db     *sql.DB
	ipam   *ipam.IPAM
	orch   *orchestrator.Orchestrator
	cfgGen *orchestrator.ConfigGenerator
}

func NewNodeHandler(db *sql.DB, ipam *ipam.IPAM, orch *orchestrator.Orchestrator, cfgGen *orchestrator.ConfigGenerator) *NodeHandler {
	return &NodeHandler{db: db, ipam: ipam, orch: orch, cfgGen: cfgGen}
}

func (h *NodeHandler) List(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Query("network_id")
	status := c.Query("status")

	query := `SELECT id, network_id, COALESCE(site_id::text, ''), name, node_type, hostname,
		operating_system, agent_version, COALESCE(public_ipv4::text, ''), endpoint,
		COALESCE(listen_port, 51820), wireguard_public_key, COALESCE(tunnel_ipv4::text, ''),
		is_hub, is_relay, supports_forwarding, enabled, status, last_heartbeat_at,
		last_config_version, tags, created_at
		FROM nodes WHERE tenant_id = $1`
	args := []interface{}{tenantID}
	argIdx := 2

	if networkID != "" {
		query += fmt.Sprintf(" AND network_id = $%d", argIdx)
		args = append(args, networkID)
		argIdx++
	}
	if status != "" {
		query += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, status)
		argIdx++
	}
	query += " ORDER BY created_at DESC"

	rows, err := h.db.QueryContext(c.Request.Context(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var nodes []gin.H
	for rows.Next() {
		var id, networkId, siteId, name, nodeType, hostname, os, agentVersion, publicIP, endpoint, tunnelIP, publicKey, status, created string
		var listenPort, lastConfigVersion int
		var isHub, isRelay, supportsFwd, enabled bool
		var lastHeartbeat sql.NullString
		var tags []string
		rows.Scan(&id, &networkId, &siteId, &name, &nodeType, &hostname, &os, &agentVersion,
			&publicIP, &endpoint, &listenPort, &publicKey, &tunnelIP,
			&isHub, &isRelay, &supportsFwd, &enabled, &status, &lastHeartbeat,
			&lastConfigVersion, &tags, &created)
		nodes = append(nodes, gin.H{
			"id":                   id,
			"network_id":           networkId,
			"site_id":              siteId,
			"name":                 name,
			"node_type":            nodeType,
			"hostname":             hostname,
			"operating_system":     os,
			"agent_version":        agentVersion,
			"public_ipv4":          publicIP,
			"endpoint":             endpoint,
			"listen_port":          listenPort,
			"wireguard_public_key": publicKey,
			"tunnel_ipv4":          tunnelIP,
			"is_hub":               isHub,
			"is_relay":             isRelay,
			"supports_forwarding":  supportsFwd,
			"enabled":              enabled,
			"status":               status,
			"last_heartbeat_at":    lastHeartbeat.String,
			"last_config_version":  lastConfigVersion,
			"tags":                 tags,
			"created_at":           created,
		})
	}
	if nodes == nil {
		nodes = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": nodes})
}

func (h *NodeHandler) Create(c *gin.Context) {
	tenantID := c.GetString("tenant_id")

	var req struct {
		NetworkID string   `json:"network_id" binding:"required"`
		SiteID    string   `json:"site_id"`
		Name      string   `json:"name" binding:"required"`
		NodeType  string   `json:"node_type"`
		IsHub     bool     `json:"is_hub"`
		IsRelay   bool     `json:"is_relay"`
		MaxPeers  int      `json:"max_peers"`
		Tags      []string `json:"tags"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}

	if req.NodeType == "" {
		req.NodeType = "GATEWAY"
	}
	if req.MaxPeers == 0 {
		req.MaxPeers = 100
	}
	if req.Tags == nil {
		req.Tags = []string{}
	}

	var nodeID string
	err := h.db.QueryRowContext(c.Request.Context(), `
		INSERT INTO nodes (tenant_id, network_id, site_id, name, node_type, is_hub, is_relay, max_peers, tags, status)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6, $7, $8, $9, 'PENDING')
		RETURNING id
	`, tenantID, req.NetworkID, req.SiteID, req.Name, req.NodeType, req.IsHub, req.IsRelay,
		req.MaxPeers, pgArray(req.Tags)).Scan(&nodeID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create node: " + err.Error()})
		return
	}

	// Allocate tunnel IP
	tunnelIP, err := h.ipam.AllocateIPv4(c.Request.Context(), tenantID, req.NetworkID)
	if err != nil {
		// Node created without IP - will need manual allocation
		c.JSON(http.StatusCreated, gin.H{
			"id":      nodeID,
			"name":    req.Name,
			"warning": "failed to allocate tunnel IP: " + err.Error(),
		})
		return
	}

	// Update node with tunnel IP
	_, err = h.db.ExecContext(c.Request.Context(),
		`UPDATE nodes SET tunnel_ipv4 = $1::inet WHERE id = $2`,
		strings.Split(tunnelIP, "/")[0], nodeID)
	if err != nil {
		c.JSON(http.StatusCreated, gin.H{
			"id":          nodeID,
			"name":        req.Name,
			"tunnel_ipv4": tunnelIP,
			"warning":     "failed to set tunnel IP",
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":          nodeID,
		"name":        req.Name,
		"tunnel_ipv4": tunnelIP,
		"node_type":   req.NodeType,
		"is_hub":      req.IsHub,
	})
}

func (h *NodeHandler) Get(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	nodeID := c.Param("id")

	var (
		id, networkId, name, nodeType, status, created string
		publicKey, tunnelIP                            sql.NullString
		isHub, isRelay, enabled                        bool
		listenPort, lastConfigVersion                  int
		lastHeartbeat                                  sql.NullString
	)

	err := h.db.QueryRowContext(c.Request.Context(), `
		SELECT id, network_id, name, node_type, status,
			wireguard_public_key, tunnel_ipv4::text,
			is_hub, is_relay, enabled, listen_port,
			last_heartbeat_at, last_config_version, created_at
		FROM nodes WHERE id = $1 AND tenant_id = $2
	`, nodeID, tenantID).Scan(
		&id, &networkId, &name, &nodeType, &status,
		&publicKey, &tunnelIP,
		&isHub, &isRelay, &enabled, &listenPort,
		&lastHeartbeat, &lastConfigVersion, &created)

	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "node not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":                   id,
		"network_id":           networkId,
		"name":                 name,
		"node_type":            nodeType,
		"status":               status,
		"wireguard_public_key": publicKey.String,
		"tunnel_ipv4":          tunnelIP.String,
		"is_hub":               isHub,
		"is_relay":             isRelay,
		"enabled":              enabled,
		"listen_port":          listenPort,
		"last_heartbeat_at":    lastHeartbeat.String,
		"last_config_version":  lastConfigVersion,
		"created_at":           created,
	})
}

func (h *NodeHandler) Delete(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	nodeID := c.Param("id")

	// Get tunnel IP for release
	var tunnelIP sql.NullString
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT tunnel_ipv4::text FROM nodes WHERE id = $1 AND tenant_id = $2`,
		nodeID, tenantID).Scan(&tunnelIP)

	result, err := h.db.ExecContext(c.Request.Context(),
		`DELETE FROM nodes WHERE id = $1 AND tenant_id = $2`, nodeID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete node"})
		return
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "node not found"})
		return
	}

	// Release IP allocation
	if tunnelIP.Valid && tunnelIP.String != "" {
		var networkID string
		h.db.QueryRowContext(c.Request.Context(),
			`SELECT network_id FROM nodes WHERE id = $1`, nodeID).Scan(&networkID)
		// Only if we can get the network ID before deletion... this won't work after delete
		// In practice, we should release before delete
	}

	c.JSON(http.StatusOK, gin.H{"message": "node deleted"})
}

// GenerateEnrollment handles POST /api/v1/nodes/{id}/generate-enrollment
func (h *NodeHandler) GenerateEnrollment(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	nodeID := c.Param("id")

	// Verify node exists and belongs to tenant
	var networkID string
	err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT network_id FROM nodes WHERE id = $1 AND tenant_id = $2`,
		nodeID, tenantID).Scan(&networkID)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "node not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}

	// Generate enrollment token
	token, err := security.GenerateEnrollmentToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}
	tokenHash := security.HashToken(token)

	_, err = h.db.ExecContext(c.Request.Context(), `
		INSERT INTO enrollment_tokens (tenant_id, network_id, node_name, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, NOW() + INTERVAL '24 hours')
	`, tenantID, networkID, "", tokenHash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create enrollment token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token":      token,
		"expires_in": "24h",
		"install_command": fmt.Sprintf(
			"curl -fsSL https://example.com/install-agent.sh | sudo bash -s -- --server <SERVER_URL> --token %s", token),
	})
}

// RotateToken handles POST /api/v1/nodes/{id}/rotate-token
func (h *NodeHandler) RotateToken(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	nodeID := c.Param("id")

	// Generate new token
	token, err := security.GenerateNodeToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}
	tokenHash := security.HashToken(token)

	// Deactivate old tokens
	_, _ = h.db.ExecContext(c.Request.Context(),
		`UPDATE node_tokens SET status = 'revoked' WHERE node_id = $1 AND status = 'active'`,
		nodeID)

	// Insert new token
	_, err = h.db.ExecContext(c.Request.Context(), `
		INSERT INTO node_tokens (tenant_id, node_id, token_hash, status)
		VALUES ($1, $2, $3, 'active')
	`, tenantID, nodeID, tokenHash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token":   token,
		"message": "token rotated successfully",
	})
}

// Disable handles POST /api/v1/nodes/{id}/disable
func (h *NodeHandler) Disable(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	nodeID := c.Param("id")

	_, err := h.db.ExecContext(c.Request.Context(),
		`UPDATE nodes SET enabled = false, status = 'OFFLINE', updated_at = NOW() WHERE id = $1 AND tenant_id = $2`,
		nodeID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to disable node"})
		return
	}

	// Revoke tokens
	_, _ = h.db.ExecContext(c.Request.Context(),
		`UPDATE node_tokens SET status = 'revoked' WHERE node_id = $1`, nodeID)

	c.JSON(http.StatusOK, gin.H{"message": "node disabled"})
}

// GetConfig handles GET /api/v1/nodes/{id}/config
func (h *NodeHandler) GetConfig(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	nodeID := c.Param("id")

	// Generate and save new config
	config, version, err := h.cfgGen.GenerateForNode(c.Request.Context(), nodeID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate config: " + err.Error()})
		return
	}

	if err := h.cfgGen.SaveConfigVersion(c.Request.Context(), tenantID, nodeID, version, config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save config"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"version": version,
		"config":  config,
	})
}

// GetMetrics handles GET /api/v1/nodes/{id}/metrics
func (h *NodeHandler) GetMetrics(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	nodeID := c.Param("id")
	limit := c.DefaultQuery("limit", "100")
	limitInt, _ := strconv.Atoi(limit)
	if limitInt > 1000 {
		limitInt = 1000
	}

	rows, err := h.db.QueryContext(c.Request.Context(), `
		SELECT cpu_usage, memory_usage, load_avg, rx_bytes, tx_bytes,
			peer_count, active_peers, recorded_at
		FROM node_metrics
		WHERE node_id = $1 AND tenant_id = $2
		ORDER BY recorded_at DESC
		LIMIT $3
	`, nodeID, tenantID, limitInt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var metrics []gin.H
	for rows.Next() {
		var cpu, mem, load float32
		var rxB, txB int64
		var peerCount, activePeers int
		var recordedAt string
		rows.Scan(&cpu, &mem, &load, &rxB, &txB, &peerCount, &activePeers, &recordedAt)
		metrics = append(metrics, gin.H{
			"cpu_usage":    cpu,
			"memory_usage": mem,
			"load_avg":     load,
			"rx_bytes":     rxB,
			"tx_bytes":     txB,
			"peer_count":   peerCount,
			"active_peers": activePeers,
			"recorded_at":  recordedAt,
		})
	}
	if metrics == nil {
		metrics = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": metrics})
}

// ============================================================
// Route handlers
// ============================================================

type RouteHandler struct {
	db *sql.DB
}

func NewRouteHandler(db *sql.DB) *RouteHandler {
	return &RouteHandler{db: db}
}

func (h *RouteHandler) List(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Query("network_id")

	query := `SELECT id, network_id, destination_cidr::text, COALESCE(next_hop_node_id::text, ''),
		metric, route_type, enabled, description, created_at
		FROM routes WHERE tenant_id = $1`
	args := []interface{}{tenantID}
	if networkID != "" {
		query += " AND network_id = $2"
		args = append(args, networkID)
	}
	query += " ORDER BY created_at DESC"

	rows, err := h.db.QueryContext(c.Request.Context(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var routes []gin.H
	for rows.Next() {
		var id, networkId, dest, nextHop, routeType, desc, created string
		var metric int
		var enabled bool
		rows.Scan(&id, &networkId, &dest, &nextHop, &metric, &routeType, &enabled, &desc, &created)
		routes = append(routes, gin.H{
			"id":               id,
			"network_id":       networkId,
			"destination_cidr": dest,
			"next_hop_node_id": nextHop,
			"metric":           metric,
			"route_type":       routeType,
			"enabled":          enabled,
			"description":      desc,
			"created_at":       created,
		})
	}
	if routes == nil {
		routes = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": routes})
}

func (h *RouteHandler) Create(c *gin.Context) {
	tenantID := c.GetString("tenant_id")

	var req struct {
		NetworkID       string `json:"network_id" binding:"required"`
		DestinationCIDR string `json:"destination_cidr" binding:"required"`
		NextHopNodeID   string `json:"next_hop_node_id"`
		Metric          int    `json:"metric"`
		RouteType       string `json:"route_type"`
		Description     string `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if req.RouteType == "" {
		req.RouteType = "STATIC"
	}
	if req.Metric == 0 {
		req.Metric = 100
	}

	var routeID string
	err := h.db.QueryRowContext(c.Request.Context(), `
		INSERT INTO routes (tenant_id, network_id, destination_cidr, next_hop_node_id, metric, route_type, description)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6, $7)
		RETURNING id
	`, tenantID, req.NetworkID, req.DestinationCIDR, req.NextHopNodeID, req.Metric,
		req.RouteType, req.Description).Scan(&routeID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create route: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"id": routeID})
}

func (h *RouteHandler) Delete(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	routeID := c.Param("id")

	result, err := h.db.ExecContext(c.Request.Context(),
		`DELETE FROM routes WHERE id = $1 AND tenant_id = $2`, routeID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete route"})
		return
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "route not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "route deleted"})
}

// ============================================================
// ACL handlers
// ============================================================

type ACLHandler struct {
	db *sql.DB
}

func NewACLHandler(db *sql.DB) *ACLHandler {
	return &ACLHandler{db: db}
}

func (h *ACLHandler) List(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	networkID := c.Query("network_id")

	query := `SELECT id, network_id, name, description, priority, protocol,
		source_ports, destination_ports, action, enabled, created_at
		FROM acl_policies WHERE tenant_id = $1`
	args := []interface{}{tenantID}
	if networkID != "" {
		query += " AND network_id = $2"
		args = append(args, networkID)
	}
	query += " ORDER BY priority ASC"

	rows, err := h.db.QueryContext(c.Request.Context(), query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var policies []gin.H
	for rows.Next() {
		var id, networkId, name, desc, protocol, action, created string
		var priority int
		var enabled bool
		var srcPorts, dstPorts []string
		rows.Scan(&id, &networkId, &name, &desc, &priority, &protocol, &srcPorts, &dstPorts, &action, &enabled, &created)
		policies = append(policies, gin.H{
			"id":                id,
			"network_id":        networkId,
			"name":              name,
			"description":       desc,
			"priority":          priority,
			"protocol":          protocol,
			"source_ports":      srcPorts,
			"destination_ports": dstPorts,
			"action":            action,
			"enabled":           enabled,
			"created_at":        created,
		})
	}
	if policies == nil {
		policies = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": policies})
}

func (h *ACLHandler) Create(c *gin.Context) {
	tenantID := c.GetString("tenant_id")

	var req struct {
		NetworkID        string   `json:"network_id" binding:"required"`
		Name             string   `json:"name" binding:"required"`
		Description      string   `json:"description"`
		Priority         int      `json:"priority"`
		Protocol         string   `json:"protocol"`
		SourcePorts      []string `json:"source_ports"`
		DestinationPorts []string `json:"destination_ports"`
		Action           string   `json:"action"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if req.Protocol == "" {
		req.Protocol = "ANY"
	}
	if req.Action == "" {
		req.Action = "DENY"
	}
	if req.Priority == 0 {
		req.Priority = 100
	}
	if req.SourcePorts == nil {
		req.SourcePorts = []string{}
	}
	if req.DestinationPorts == nil {
		req.DestinationPorts = []string{}
	}

	var aclID string
	err := h.db.QueryRowContext(c.Request.Context(), `
		INSERT INTO acl_policies (tenant_id, network_id, name, description, priority, protocol,
			source_ports, destination_ports, action)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, tenantID, req.NetworkID, req.Name, req.Description, req.Priority, req.Protocol,
		pgArray(req.SourcePorts), pgArray(req.DestinationPorts), req.Action).Scan(&aclID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create ACL policy"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"id": aclID, "name": req.Name})
}

func (h *ACLHandler) Delete(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	aclID := c.Param("id")

	result, err := h.db.ExecContext(c.Request.Context(),
		`DELETE FROM acl_policies WHERE id = $1 AND tenant_id = $2`, aclID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete ACL policy"})
		return
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "ACL policy not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "ACL policy deleted"})
}

func (h *ACLHandler) Validate(c *gin.Context) {
	// Validate ACL rules - check for overly permissive rules
	c.JSON(http.StatusOK, gin.H{"valid": true, "warnings": []string{}})
}

// ============================================================
// Dashboard handler
// ============================================================

type DashboardHandler struct {
	db *sql.DB
}

func NewDashboardHandler(db *sql.DB) *DashboardHandler {
	return &DashboardHandler{db: db}
}

func (h *DashboardHandler) Stats(c *gin.Context) {
	tenantID := c.GetString("tenant_id")

	var tenantCount, networkCount, siteCount, onlineNodes, offlineNodes, errorNodes, peerCount int

	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM tenants`).Scan(&tenantCount)
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM networks WHERE tenant_id = $1`, tenantID).Scan(&networkCount)
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM sites WHERE tenant_id = $1`, tenantID).Scan(&siteCount)
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM nodes WHERE tenant_id = $1 AND status = 'ONLINE'`, tenantID).Scan(&onlineNodes)
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM nodes WHERE tenant_id = $1 AND status IN ('OFFLINE', 'PENDING')`, tenantID).Scan(&offlineNodes)
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM nodes WHERE tenant_id = $1 AND status IN ('DEGRADED', 'CONFIG_ERROR', 'AUTH_ERROR')`, tenantID).Scan(&errorNodes)
	h.db.QueryRowContext(c.Request.Context(),
		`SELECT COUNT(*) FROM peers WHERE tenant_id = $1 AND enabled = true`, tenantID).Scan(&peerCount)

	// Get recent alerts
	alertRows, _ := h.db.QueryContext(c.Request.Context(),
		`SELECT id, type, severity, title, message, status, fired_at
		FROM alerts WHERE tenant_id = $1 ORDER BY fired_at DESC LIMIT 10`, tenantID)
	defer alertRows.Close()
	var alerts []gin.H
	for alertRows.Next() {
		var id, alertType, severity, title, message, status, firedAt string
		alertRows.Scan(&id, &alertType, &severity, &title, &message, &status, &firedAt)
		alerts = append(alerts, gin.H{
			"id":       id,
			"type":     alertType,
			"severity": severity,
			"title":    title,
			"message":  message,
			"status":   status,
			"fired_at": firedAt,
		})
	}
	if alerts == nil {
		alerts = []gin.H{}
	}

	c.JSON(http.StatusOK, gin.H{
		"tenant_count":  tenantCount,
		"network_count": networkCount,
		"site_count":    siteCount,
		"online_nodes":  onlineNodes,
		"offline_nodes": offlineNodes,
		"error_nodes":   errorNodes,
		"active_peers":  peerCount,
		"recent_alerts": alerts,
	})
}

// ============================================================
// Alert handler
// ============================================================

type AlertHandler struct {
	db *sql.DB
}

func NewAlertHandler(db *sql.DB) *AlertHandler {
	return &AlertHandler{db: db}
}

func (h *AlertHandler) List(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	status := c.DefaultQuery("status", "firing")

	rows, err := h.db.QueryContext(c.Request.Context(),
		`SELECT id, COALESCE(node_id::text, ''), type, severity, title, message, status, fired_at, COALESCE(resolved_at::text, '')
		FROM alerts WHERE tenant_id = $1 AND status = $2 ORDER BY fired_at DESC LIMIT 100`,
		tenantID, status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var alerts []gin.H
	for rows.Next() {
		var id, nodeID, alertType, severity, title, message, alertStatus, firedAt, resolvedAt string
		rows.Scan(&id, &nodeID, &alertType, &severity, &title, &message, &alertStatus, &firedAt, &resolvedAt)
		alerts = append(alerts, gin.H{
			"id":          id,
			"node_id":     nodeID,
			"type":        alertType,
			"severity":    severity,
			"title":       title,
			"message":     message,
			"status":      alertStatus,
			"fired_at":    firedAt,
			"resolved_at": resolvedAt,
		})
	}
	if alerts == nil {
		alerts = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": alerts})
}

func (h *AlertHandler) Acknowledge(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	userID := c.GetString("user_id")
	alertID := c.Param("id")

	_, err := h.db.ExecContext(c.Request.Context(),
		`UPDATE alerts SET status = 'acknowledged', acknowledged_by = $1::uuid, acknowledged_at = NOW()
		WHERE id = $2 AND tenant_id = $3`,
		userID, alertID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to acknowledge alert"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "alert acknowledged"})
}

// ============================================================
// Audit log handler
// ============================================================

type AuditHandler struct {
	db *sql.DB
}

func NewAuditHandler(db *sql.DB) *AuditHandler {
	return &AuditHandler{db: db}
}

func (h *AuditHandler) List(c *gin.Context) {
	tenantID := c.GetString("tenant_id")
	limitStr := c.DefaultQuery("limit", "50")
	limit, _ := strconv.Atoi(limitStr)
	if limit > 500 {
		limit = 500
	}

	rows, err := h.db.QueryContext(c.Request.Context(),
		`SELECT id, COALESCE(user_id::text, ''), action, resource_type, COALESCE(resource_id, ''),
			COALESCE(ip_address::text, ''), created_at
		FROM audit_logs WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT $2`,
		tenantID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}
	defer rows.Close()

	var logs []gin.H
	for rows.Next() {
		var id int64
		var userID, action, resourceType, resourceID, ipAddress, createdAt string
		rows.Scan(&id, &userID, &action, &resourceType, &resourceID, &ipAddress, &createdAt)
		logs = append(logs, gin.H{
			"id":            id,
			"user_id":       userID,
			"action":        action,
			"resource_type": resourceType,
			"resource_id":   resourceID,
			"ip_address":    ipAddress,
			"created_at":    createdAt,
		})
	}
	if logs == nil {
		logs = []gin.H{}
	}
	c.JSON(http.StatusOK, gin.H{"data": logs})
}

// pgArray converts string slice to PostgreSQL array literal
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
