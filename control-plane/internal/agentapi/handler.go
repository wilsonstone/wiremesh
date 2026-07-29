package agentapi

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wiremesh/control-plane/internal/orchestrator"
	"github.com/wiremesh/control-plane/internal/security"
)

// Handler handles all Agent API endpoints
type Handler struct {
	db           *sql.DB
	cfgGen       *orchestrator.ConfigGenerator
	orch         *orchestrator.Orchestrator
	signingKey   string
	timeSkewSec  int
}

// NewHandler creates a new agent API handler
func NewHandler(db *sql.DB, cfgGen *orchestrator.ConfigGenerator, orch *orchestrator.Orchestrator, signingKey string, timeSkewSec int) *Handler {
	return &Handler{
		db:          db,
		cfgGen:      cfgGen,
		orch:        orch,
		signingKey:  signingKey,
		timeSkewSec: timeSkewSec,
	}
}

// EnrollRequest represents agent enrollment request
type EnrollRequest struct {
	EnrollmentToken string            `json:"enrollment_token"`
	PublicKey       string            `json:"public_key"`
	Hostname        string            `json:"hostname"`
	OS              string            `json:"operating_system"`
	Arch            string            `json:"architecture"`
	AgentVersion    string            `json:"agent_version"`
	ListenPort      int               `json:"listen_port"`
	Supports        map[string]bool   `json:"supports"`
	PrivateAddrs    []string          `json:"private_addresses"`
}

// EnrollResponse represents enrollment response
type EnrollResponse struct {
	NodeID      string `json:"node_id"`
	NodeToken   string `json:"node_token"`
	TunnelIPv4  string `json:"tunnel_ipv4"`
	NetworkID   string `json:"network_id"`
	PollInterval int   `json:"poll_interval_seconds"`
}

// Enroll handles POST /api/v1/agent/enroll
func (h *Handler) Enroll(c *gin.Context) {
	var req EnrollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: " + err.Error()})
		return
	}

	// Verify enrollment token
	tokenHash := security.HashToken(req.EnrollmentToken)
	var (
		tokenID    string
		tenantID   string
		networkID  sql.NullString
		siteID     sql.NullString
		nodeName   sql.NullString
		expiresAt  time.Time
		used       bool
	)
	err := h.db.QueryRowContext(c.Request.Context(), `
		SELECT id, tenant_id, network_id, site_id, node_name, expires_at, used
		FROM enrollment_tokens WHERE token_hash = $1
	`, tokenHash).Scan(&tokenID, &tenantID, &networkID, &siteID, &nodeName, &expiresAt, &used)

	if err == sql.ErrNoRows {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid enrollment token"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}

	// Check if token is already used
	if used {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "enrollment token already used"})
		return
	}

	// Check if token is expired
	if time.Now().After(expiresAt) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "enrollment token expired"})
		return
	}

	// Validate public key format (WireGuard keys are 44 base64 chars)
	if len(req.PublicKey) != 44 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid WireGuard public key"})
		return
	}

	// Get client IP for node endpoint
	clientIP := c.ClientIP()

	// Determine node name
	name := ""
	if nodeName.Valid && nodeName.String != "" {
		name = nodeName.String
	} else if req.Hostname != "" {
		name = req.Hostname
	} else {
		name = "node-" + tokenID[:8]
	}

	// Create node record
	var nodeID string
	err = h.db.QueryRowContext(c.Request.Context(), `
		INSERT INTO nodes (tenant_id, network_id, site_id, name, node_type, hostname,
			operating_system, architecture, agent_version, public_ipv4,
			listen_port, wireguard_public_key, endpoint,
			supports_forwarding, supports_nftables, supports_ipv4, supports_ipv6,
			private_addresses, status, enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::inet,
			$11, $12, $13, $14, $15, $16, $17, $18, 'PENDING', true)
		RETURNING id
	`,
		tenantID,
		networkID.String,
		siteID,
		name,
		"GATEWAY",
		req.Hostname,
		req.OS,
		req.Arch,
		req.AgentVersion,
		clientIP,
		req.ListenPort,
		req.PublicKey,
		clientIP,
		req.Supports["forwarding"],
		req.Supports["nftables"],
		true, // supports_ipv4
		req.Supports["ipv6"],
		pgArray(req.PrivateAddrs),
	).Scan(&nodeID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create node: " + err.Error()})
		return
	}

	// Allocate tunnel IP
	tunnelIP := ""
	if networkID.Valid && networkID.String != "" {
		// Use raw SQL for IPAM
		var cidrStr string
		err := h.db.QueryRowContext(c.Request.Context(),
			`SELECT tunnel_cidr_ipv4::text FROM networks WHERE id = $1`, networkID.String).Scan(&cidrStr)
		if err == nil {
			// Simple sequential allocation
			var existingCount int
			h.db.QueryRowContext(c.Request.Context(),
				`SELECT COUNT(*) FROM ip_allocations WHERE network_id = $1 AND status = 'ALLOCATED'`,
				networkID.String).Scan(&existingCount)

			// Parse CIDR and allocate next IP
			parts := strings.Split(cidrStr, "/")
			if len(parts) == 2 {
				ipBase := parts[0]
				ipParts := strings.Split(ipBase, ".")
				if len(ipParts) == 4 {
					lastOctet := existingCount + 1
					if lastOctet < 255 {
						tunnelIP = fmt.Sprintf("%s.%s.%s.%d", ipParts[0], ipParts[1], ipParts[2], lastOctet)
						// Save allocation
						h.db.ExecContext(c.Request.Context(), `
							INSERT INTO ip_allocations (tenant_id, network_id, pool_id, address, address_family, status)
							VALUES ($1, $2, NULL, $3::inet, 4, 'ALLOCATED')
						`, tenantID, networkID.String, tunnelIP)
						// Update node
						h.db.ExecContext(c.Request.Context(),
							`UPDATE nodes SET tunnel_ipv4 = $1::inet WHERE id = $2`, tunnelIP, nodeID)
					}
				}
			}
		}
	}

	// Generate node token
	nodeToken, err := security.GenerateNodeToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate node token"})
		return
	}
	nodeTokenHash := security.HashToken(nodeToken)

	_, err = h.db.ExecContext(c.Request.Context(), `
		INSERT INTO node_tokens (tenant_id, node_id, token_hash, status)
		VALUES ($1, $2, $3, 'active')
	`, tenantID, nodeID, nodeTokenHash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save node token"})
		return
	}

	// Mark enrollment token as used
	_, err = h.db.ExecContext(c.Request.Context(), `
		UPDATE enrollment_tokens SET used = true, used_at = NOW(), used_by_node_id = $1 WHERE id = $2
	`, nodeID, tokenID)
	if err != nil {
		// Log but don't fail - node is already created
	}

	// Generate peers if network has other nodes
	if networkID.Valid {
		_ = h.orch.GeneratePeers(c.Request.Context(), tenantID, networkID.String)
	}

	// Log audit
	h.db.ExecContext(c.Request.Context(), `
		INSERT INTO audit_logs (tenant_id, node_id, action, resource_type, resource_id, details, ip_address)
		VALUES ($1, $2, 'node.enroll', 'node', $3, '{}', $4::inet)
	`, tenantID, nodeID, nodeID, clientIP)

	c.JSON(http.StatusOK, EnrollResponse{
		NodeID:       nodeID,
		NodeToken:    nodeToken,
		TunnelIPv4:   tunnelIP,
		NetworkID:    networkID.String,
		PollInterval: 10,
	})
}

// HeartbeatRequest represents agent heartbeat
type HeartbeatRequest struct {
	PublicIP        string  `json:"public_ip"`
	CPUUsage        float32 `json:"cpu_usage"`
	MemoryUsage     float32 `json:"memory_usage"`
	LoadAvg         float32 `json:"load_avg"`
	AgentVersion    string  `json:"agent_version"`
	ConfigVersion   int64   `json:"config_version"`
	Hostname        string  `json:"hostname"`
	OperatingSystem string  `json:"operating_system"`
}

// Heartbeat handles POST /api/v1/agent/heartbeat
func (h *Handler) Heartbeat(c *gin.Context) {
	nodeID := c.GetString("node_id")
	tenantID := c.GetString("tenant_id")

	var req HeartbeatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	clientIP := c.ClientIP()

	// Update node status and heartbeat
	_, err := h.db.ExecContext(c.Request.Context(), `
		UPDATE nodes SET
			status = 'ONLINE',
			last_heartbeat_at = NOW(),
			agent_version = $3,
			public_ipv4 = $4::inet,
			updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2
	`, nodeID, tenantID, req.AgentVersion, clientIP)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update heartbeat"})
		return
	}

	// Store heartbeat record
	_, _ = h.db.ExecContext(c.Request.Context(), `
		INSERT INTO node_heartbeats (tenant_id, node_id, public_ip, cpu_usage, memory_usage, load_avg, agent_version, config_version)
		VALUES ($1, $2, $3::inet, $4, $5, $6, $7, $8)
	`, tenantID, nodeID, clientIP, req.CPUUsage, req.MemoryUsage, req.LoadAvg, req.AgentVersion, req.ConfigVersion)

	// Store metrics
	_, _ = h.db.ExecContext(c.Request.Context(), `
		INSERT INTO node_metrics (tenant_id, node_id, cpu_usage, memory_usage, load_avg, peer_count, active_peers)
		VALUES ($1, $2, $3, $4, $5, 0, 0)
	`, tenantID, nodeID, req.CPUUsage, req.MemoryUsage, req.LoadAvg)

	c.JSON(http.StatusOK, gin.H{
		"status":         "ok",
		"server_time":    time.Now().UTC().Format(time.RFC3339),
		"poll_interval":  10,
	})
}

// GetConfig handles GET /api/v1/agent/config
func (h *Handler) GetConfig(c *gin.Context) {
	nodeID := c.GetString("node_id")
	tenantID := c.GetString("tenant_id")
	currentVersion := c.Query("version")

	// Check if node has a newer config version
	var lastConfigVersion int64
	err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT last_config_version FROM nodes WHERE id = $1 AND tenant_id = $2`,
		nodeID, tenantID).Scan(&lastConfigVersion)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "node not found"})
		return
	}

	// If agent reports same version, return 304
	if currentVersion != "" {
		clientVersion := parseInt64(currentVersion)
		if clientVersion >= lastConfigVersion && lastConfigVersion > 0 {
			// Generate new config
			config, version, err := h.cfgGen.GenerateForNode(c.Request.Context(), nodeID, tenantID)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate config"})
				return
			}

			// Check if config actually changed
			if version == clientVersion {
				c.JSON(http.StatusNotModified, gin.H{"message": "config up to date"})
				return
			}

			// Save and return
			_ = h.cfgGen.SaveConfigVersion(c.Request.Context(), tenantID, nodeID, version, config)

			payload, _ := json.Marshal(config)
			signature := security.SignConfig(string(payload), h.signingKey)

			c.JSON(http.StatusOK, gin.H{
				"version":   version,
				"config":    config,
				"signature": signature,
			})
			return
		}
	}

	// Generate fresh config
	config, version, err := h.cfgGen.GenerateForNode(c.Request.Context(), nodeID, tenantID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate config: " + err.Error()})
		return
	}

	if err := h.cfgGen.SaveConfigVersion(c.Request.Context(), tenantID, nodeID, version, config); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save config"})
		return
	}

	payload, _ := json.Marshal(config)
	signature := security.SignConfig(string(payload), h.signingKey)

	c.JSON(http.StatusOK, gin.H{
		"version":   version,
		"config":    config,
		"signature": signature,
	})
}

// ConfigResultRequest represents config application result
type ConfigResultRequest struct {
	Version     int64  `json:"version"`
	Success     bool   `json:"success"`
	Error       string `json:"error"`
	AppliedAt   string `json:"applied_at"`
}

// ConfigResult handles POST /api/v1/agent/config-result
func (h *Handler) ConfigResult(c *gin.Context) {
	nodeID := c.GetString("node_id")
	tenantID := c.GetString("tenant_id")

	var req ConfigResultRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	status := "APPLIED"
	if !req.Success {
		status = "FAILED"
	}

	// Update config version status
	_, err := h.db.ExecContext(c.Request.Context(), `
		UPDATE config_versions SET status = $3, error_message = $4,
			applied_at = CASE WHEN $3 = 'APPLIED' THEN NOW() ELSE applied_at END
		WHERE node_id = $1 AND version = $2
	`, nodeID, req.Version, status, req.Error)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update config status"})
		return
	}

	// Update node status
	if req.Success {
		_, _ = h.db.ExecContext(c.Request.Context(),
			`UPDATE nodes SET status = 'ONLINE', last_config_version = $3 WHERE id = $1 AND tenant_id = $2`,
			nodeID, tenantID, req.Version)
	} else {
		_, _ = h.db.ExecContext(c.Request.Context(),
			`UPDATE nodes SET status = 'CONFIG_ERROR' WHERE id = $1 AND tenant_id = $2`,
			nodeID, tenantID)

		// Create alert
		alertFingerprint := fmt.Sprintf("config_error:%s:%d", nodeID, req.Version)
		h.db.ExecContext(c.Request.Context(), `
			INSERT INTO alerts (tenant_id, node_id, type, severity, title, message, status, fingerprint)
			VALUES ($1, $2, 'config_error', 'critical', 'Configuration Application Failed',
				$3, 'firing', $4)
			ON CONFLICT DO NOTHING
		`, tenantID, nodeID, req.Error, alertFingerprint)
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// MetricsReport represents metrics reported by agent
type MetricsReport struct {
	NodeMetrics NodeMetricsReport `json:"node_metrics"`
	PeerMetrics []PeerMetricItem  `json:"peer_metrics"`
}

type NodeMetricsReport struct {
	RxBytes     int64   `json:"rx_bytes"`
	TxBytes     int64   `json:"tx_bytes"`
	RxRate      float32 `json:"rx_rate"`
	TxRate      float32 `json:"tx_rate"`
	PeerCount   int     `json:"peer_count"`
	ActivePeers int     `json:"active_peers"`
}

type PeerMetricItem struct {
	PeerID         string  `json:"peer_id"`
	PublicKey      string  `json:"public_key"`
	RxBytes        int64   `json:"rx_bytes"`
	TxBytes        int64   `json:"tx_bytes"`
	LatestHandshake string `json:"latest_handshake"`
	Endpoint       string  `json:"endpoint"`
	EstimatedRTT   float32 `json:"estimated_rtt"`
	PacketLoss     float32 `json:"packet_loss"`
	Status         string  `json:"status"`
}

// Metrics handles POST /api/v1/agent/metrics
func (h *Handler) Metrics(c *gin.Context) {
	nodeID := c.GetString("node_id")
	tenantID := c.GetString("tenant_id")

	var req MetricsReport
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	// Store node metrics
	_, _ = h.db.ExecContext(c.Request.Context(), `
		INSERT INTO node_metrics (tenant_id, node_id, rx_bytes, tx_bytes, rx_rate, tx_rate, peer_count, active_peers)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, tenantID, nodeID, req.NodeMetrics.RxBytes, req.NodeMetrics.TxBytes,
		req.NodeMetrics.RxRate, req.NodeMetrics.TxRate,
		req.NodeMetrics.PeerCount, req.NodeMetrics.ActivePeers)

	// Store peer metrics
	for _, pm := range req.PeerMetrics {
		// Find peer by public key
		var peerID string
		err := h.db.QueryRowContext(c.Request.Context(), `
			SELECT id FROM peers
			WHERE source_node_id = $1 AND target_public_key = $2
			LIMIT 1
		`, nodeID, pm.PublicKey).Scan(&peerID)

		if err != nil {
			continue
		}

		var handshakeTime sql.NullString
		if pm.LatestHandshake != "" {
			handshakeTime.Scan(pm.LatestHandshake)
		}

		_, _ = h.db.ExecContext(c.Request.Context(), `
			INSERT INTO peer_metrics (tenant_id, peer_id, source_node_id, target_node_id,
				latest_handshake_at, rx_bytes, tx_bytes, endpoint, estimated_rtt, packet_loss, status)
			VALUES ($1, $2, $3, $3, NULLIF($4, '')::timestamptz, $5, $6, $7, $8, $9, $10)
		`, tenantID, peerID, nodeID, pm.LatestHandshake,
			pm.RxBytes, pm.TxBytes, pm.Endpoint,
			pm.EstimatedRTT, pm.PacketLoss, pm.Status)
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// Events handles POST /api/v1/agent/events
func (h *Handler) Events(c *gin.Context) {
	nodeID := c.GetString("node_id")
	tenantID := c.GetString("tenant_id")

	var events []map[string]interface{}
	if err := c.ShouldBindJSON(&events); err != nil {
		// Try single event
		var event map[string]interface{}
		if err := c.ShouldBindJSON(&event); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
			return
		}
		events = []map[string]interface{}{event}
	}

	for _, event := range events {
		eventType, _ := event["type"].(string)
		message, _ := event["message"].(string)
		severity, _ := event["severity"].(string)
		if severity == "" {
			severity = "info"
		}

		// Store as alert if it's an error/warning
		if severity == "error" || severity == "warning" {
			fingerprint := fmt.Sprintf("agent_event:%s:%s", nodeID, eventType)
			h.db.ExecContext(c.Request.Context(), `
				INSERT INTO alerts (tenant_id, node_id, type, severity, title, message, status, fingerprint)
				VALUES ($1, $2, $3, $4, $5, $6, 'firing', $7)
				ON CONFLICT DO NOTHING
			`, tenantID, nodeID, eventType, severity, eventType, message, fingerprint)
		}

		// Log audit
		details, _ := json.Marshal(event)
		h.db.ExecContext(c.Request.Context(), `
			INSERT INTO audit_logs (tenant_id, node_id, action, resource_type, details)
			VALUES ($1, $2, $3, 'agent_event', $4)
		`, tenantID, nodeID, eventType, string(details))
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// RotateKey handles POST /api/v1/agent/rotate-key
func (h *Handler) RotateKey(c *gin.Context) {
	nodeID := c.GetString("node_id")
	tenantID := c.GetString("tenant_id")

	var req struct {
		NewPublicKey string `json:"new_public_key"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	if len(req.NewPublicKey) != 44 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid public key"})
		return
	}

	_, err := h.db.ExecContext(c.Request.Context(),
		`UPDATE nodes SET wireguard_public_key = $3, updated_at = NOW() WHERE id = $1 AND tenant_id = $2`,
		nodeID, tenantID, req.NewPublicKey)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update key"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "public key updated"})
}

// AgentAuthMiddleware validates node token authentication
func (h *Handler) AgentAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		nodeID := c.GetHeader("X-Node-Id")
		token := c.GetHeader("X-Node-Token")

		if nodeID == "" || token == "" {
			// Also check Authorization header
			authHeader := c.GetHeader("Authorization")
			if authHeader != "" {
				parts := strings.SplitN(authHeader, " ", 2)
				if len(parts) == 2 && parts[0] == "Bearer" {
					token = parts[1]
				}
			}
		}

		if nodeID == "" || token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing node credentials"})
			c.Abort()
			return
		}

		tokenHash := security.HashToken(token)

		// Validate token
		var (
			tenantID string
			status   string
			nodeEnabled bool
		)
		err := h.db.QueryRowContext(c.Request.Context(), `
			SELECT n.tenant_id, nt.status, n.enabled
			FROM node_tokens nt
			JOIN nodes n ON n.id = nt.node_id
			WHERE nt.node_id = $1 AND nt.token_hash = $2 AND nt.status = 'active'
		`, nodeID, tokenHash).Scan(&tenantID, &status, &nodeEnabled)

		if err == sql.ErrNoRows {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid node credentials"})
			c.Abort()
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
			c.Abort()
			return
		}

		if !nodeEnabled {
			c.JSON(http.StatusForbidden, gin.H{"error": "node is disabled"})
			c.Abort()
			return
		}

		// Update last used
		_, _ = h.db.ExecContext(c.Request.Context(),
			`UPDATE node_tokens SET last_used_at = NOW() WHERE token_hash = $1`, tokenHash)

		c.Set("node_id", nodeID)
		c.Set("tenant_id", tenantID)
		c.Next()
	}
}

func pgArray(items []string) string {
	if len(items) == 0 {
		return "{}"
	}
	return "{" + strings.Join(items, ",") + "}"
}

func parseInt64(s string) int64 {
	var n int64
	fmt.Sscanf(s, "%d", &n)
	return n
}
