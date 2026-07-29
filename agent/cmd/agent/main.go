package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/wiremesh/agent/internal/config"
	"github.com/wiremesh/agent/internal/heartbeat"
	"github.com/wiremesh/agent/internal/metrics"
	"github.com/wiremesh/agent/internal/nftables"
	"github.com/wiremesh/agent/internal/registrar"
	"github.com/wiremesh/agent/internal/routing"
	"github.com/wiremesh/agent/internal/store"
	"github.com/wiremesh/agent/internal/wireguard"
)

var (
	version = "0.1.0"
)

func main() {
	configPath := flag.String("config", "/etc/wiremesh/agent.yaml", "Path to config file")
	serverURL := flag.String("server", "", "Control plane server URL")
	enrollmentToken := flag.String("token", "", "Enrollment token")
	nodeName := flag.String("name", "", "Node name (overrides config)")
	_ = nodeName
	dataDir := flag.String("data-dir", "/var/lib/wiremesh-agent", "Data directory")
	showVersion := flag.Bool("version", false, "Show version")
	flag.Parse()

	if *showVersion {
		fmt.Printf("WireMesh Agent v%s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return
	}

	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Printf("WireMesh Agent v%s starting...", version)

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Override with command line flags
	if *serverURL != "" {
		cfg.ServerURL = *serverURL
	}
	if *enrollmentToken != "" {
		cfg.EnrollmentToken = *enrollmentToken
	}
	if *dataDir != "" {
		cfg.DataDirectory = *dataDir
	}

	if cfg.ServerURL == "" {
		log.Fatalf("Server URL is required. Use --server or set server_url in config.")
	}

	// Ensure data directory exists
	if err := os.MkdirAll(cfg.DataDirectory, 0700); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	// Check if we need to enroll or if we have existing credentials
	agent := NewAgent(cfg)

	if cfg.EnrollmentToken != "" && !cfg.HasCredentials() {
		// Enrollment flow
		log.Println("Starting enrollment process...")
		if err := agent.Enroll(); err != nil {
			log.Fatalf("Enrollment failed: %v", err)
		}
		log.Println("Enrollment successful!")
	} else if cfg.HasCredentials() {
		// Load existing credentials
		if err := cfg.LoadCredentials(); err != nil {
			log.Fatalf("Failed to load credentials: %v", err)
		}
		log.Printf("Loaded credentials for node: %s", cfg.NodeID)
	} else {
		log.Fatalf("No credentials found and no enrollment token provided. Use --token to enroll.")
	}

	// Start the agent main loop
	agent.Run()
}

// Agent represents the WireMesh node agent
type Agent struct {
	cfg          *config.Config
	httpClient   *http.Client
	heartbeat    *heartbeat.HeartbeatClient
	configClient *store.ConfigClient
}

// NewAgent creates a new Agent instance
func NewAgent(cfg *config.Config) *Agent {
	return &Agent{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		heartbeat:    heartbeat.New(cfg),
		configClient: store.New(cfg),
	}
}

// Enroll performs the enrollment process
func (a *Agent) Enroll() error {
	// Generate WireGuard key pair
	log.Println("Generating WireGuard key pair...")
	keyPair, err := wireguard.GenerateKeyPair()
	if err != nil {
		return fmt.Errorf("failed to generate key pair: %w", err)
	}

	// Save private key
	if err := wireguard.SavePrivateKey(a.cfg.PrivateKeyPath(), keyPair.PrivateKey); err != nil {
		return fmt.Errorf("failed to save private key: %w", err)
	}
	log.Printf("Private key saved to %s (permissions: 0600)", a.cfg.PrivateKeyPath())

	// Save public key
	if err := os.WriteFile(a.cfg.PublicKeyPath(), []byte(keyPair.PublicKey), 0644); err != nil {
		return fmt.Errorf("failed to save public key: %w", err)
	}

	// Register with control plane
	log.Println("Registering with control plane...")
	registrarClient := registrar.New(a.cfg)
	resp, err := registrarClient.Enroll(keyPair)
	if err != nil {
		return fmt.Errorf("enrollment failed: %w", err)
	}

	// Save credentials
	if err := a.cfg.SaveCredentials(resp.NodeID, resp.NodeToken); err != nil {
		return fmt.Errorf("failed to save credentials: %w", err)
	}

	log.Printf("Node ID: %s", resp.NodeID)
	log.Printf("Tunnel IPv4: %s", resp.TunnelIPv4)
	log.Printf("Network ID: %s", resp.NetworkID)

	return nil
}

// Run starts the main agent loop
func (a *Agent) Run() {
	log.Println("Agent starting main loop...")

	// Setup signal handling for graceful shutdown
	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, syscall.SIGINT, syscall.SIGTERM)

	// Start heartbeat ticker
	heartbeatTicker := time.NewTicker(time.Duration(a.cfg.HeartbeatInterval) * time.Second)
	defer heartbeatTicker.Stop()

	// Start config poll ticker
	configTicker := time.NewTicker(time.Duration(a.cfg.PollIntervalSeconds) * time.Second)
	defer configTicker.Stop()

	// Start metrics ticker
	metricsTicker := time.NewTicker(time.Duration(a.cfg.MetricsInterval) * time.Second)
	defer metricsTicker.Stop()

	// Start quality probe ticker
	var probeTicker *time.Ticker
	if a.cfg.QualityProbeEnabled {
		probeTicker = time.NewTicker(time.Duration(a.cfg.QualityProbeInterval) * time.Second)
		defer probeTicker.Stop()
	}

	// Initial config fetch
	go a.pollConfig()

	// Initial heartbeat
	go a.sendHeartbeat()

	// Try to apply existing config on startup
	go a.applyExistingConfig()

	log.Println("Agent is running")

	for {
		select {
		case <-heartbeatTicker.C:
			go a.sendHeartbeat()

		case <-configTicker.C:
			go a.pollConfig()

		case <-metricsTicker.C:
			go a.collectAndReportMetrics()

		case <-probeTicker.C:
			go a.runQualityProbes()

		case <-stopCh:
			log.Println("Received shutdown signal, stopping...")
			a.shutdown()
			return
		}
	}
}

// sendHeartbeat sends a heartbeat to the control plane
func (a *Agent) sendHeartbeat() {
	sysMetrics, err := metrics.Collect()
	if err != nil {
		log.Printf("Failed to collect metrics: %v", err)
		return
	}

	currentVersion := a.configClient.LoadConfigVersion()

	req := &heartbeat.HeartbeatRequest{
		CPUUsage:        sysMetrics.CPUUsage,
		MemoryUsage:     sysMetrics.MemoryUsage,
		LoadAvg:         sysMetrics.LoadAvg,
		AgentVersion:    version,
		ConfigVersion:   currentVersion,
		Hostname:        sysMetrics.Hostname,
		OperatingSystem: sysMetrics.OS,
	}

	resp, err := a.heartbeat.Send(req)
	if err != nil {
		log.Printf("Heartbeat failed (control plane may be unreachable): %v", err)
		// Continue running - existing WireGuard tunnels stay up
		return
	}

	log.Printf("Heartbeat OK (server time: %s, poll: %ds)", resp.ServerTime, resp.PollInterval)
}

// pollConfig fetches and applies new configuration
func (a *Agent) pollConfig() {
	currentVersion := a.configClient.LoadConfigVersion()

	resp, err := a.configClient.Fetch(currentVersion)
	if err != nil {
		log.Printf("Config fetch failed: %v", err)
		return
	}

	if resp == nil {
		// Config is up to date
		return
	}

	log.Printf("Received new config version %d (was %d)", resp.Config.Version, currentVersion)

	// Apply the new config
	if err := a.applyConfig(&resp.Config, resp.Signature); err != nil {
		log.Printf("Failed to apply config: %v", err)

		// Report failure to control plane
		a.configClient.ReportResult(&store.ConfigResultRequest{
			Version:   resp.Config.Version,
			Success:   false,
			Error:     err.Error(),
			AppliedAt: time.Now().UTC().Format(time.RFC3339),
		})

		// Attempt rollback
		if err := a.rollbackConfig(); err != nil {
			log.Printf("Rollback also failed: %v", err)
		}
		return
	}

	log.Printf("Config version %d applied successfully", resp.Config.Version)
}

// applyConfig applies a new configuration atomically
func (a *Agent) applyConfig(config *store.ConfigPayload, signature string) error {
	// Step 1: Backup current config
	if err := a.configClient.BackupCurrentConfig(); err != nil {
		return fmt.Errorf("failed to backup current config: %w", err)
	}

	// Step 2: Read local private key
	privateKey, err := wireguard.LoadPrivateKey(a.cfg.PrivateKeyPath())
	if err != nil {
		return fmt.Errorf("failed to read private key: %w", err)
	}

	// Step 3: Generate WireGuard config text
	wgConfig := wireguard.GenerateWGConfig(
		wireguard.InterfaceConfig{
			PrivateKey: privateKey,
			Address:    config.Interface.Address,
			ListenPort: config.Interface.ListenPort,
			MTU:        config.Interface.MTU,
			DNS:        config.Interface.DNS,
		},
		convertPeers(config.Peers),
	)

	// Step 4: Validate config
	if err := wireguard.ValidateConfig(wgConfig); err != nil {
		return fmt.Errorf("config validation failed: %w", err)
	}

	// Step 5: Write config to temporary file
	tempConfigPath := filepath.Join(a.cfg.DataDirectory, "wg_pending.conf")
	if err := os.WriteFile(tempConfigPath, []byte(wgConfig), 0600); err != nil {
		return fmt.Errorf("failed to write temp config: %w", err)
	}

	// Step 6: Apply WireGuard config
	if err := wireguard.ApplyConfig(a.cfg.WireGuardInterface, tempConfigPath); err != nil {
		return fmt.Errorf("failed to apply WireGuard config: %w", err)
	}

	// Step 7: Apply routes
	if len(config.Routes) > 0 {
		routes := make([]routing.RouteConfig, len(config.Routes))
		for i, r := range config.Routes {
			routes[i] = routing.RouteConfig{
				Destination: r.Destination,
				NextHop:     r.NextHop,
				Metric:      r.Metric,
				Type:        r.Type,
			}
		}
		if err := routing.ApplyRoutes(a.cfg.WireGuardInterface, routes); err != nil {
			log.Printf("Warning: failed to apply some routes: %v", err)
			// Non-fatal - WireGuard config is already applied
		}
	}

	// Step 8: Apply nftables rules
	if len(config.NftRules) > 0 && nftables.IsAvailable() {
		_ = nftables.InitTable()
		rules := make([]nftables.Rule, len(config.NftRules))
		for i, r := range config.NftRules {
			rules[i] = nftables.Rule{
				Table:   r.Table,
				Chain:   r.Chain,
				Rule:    r.Rule,
				Comment: r.Comment,
			}
		}
		if err := nftables.ApplyRules(rules); err != nil {
			log.Printf("Warning: failed to apply nftables rules: %v", err)
		}
	}

	// Step 9: Save new config
	if err := a.configClient.SaveCurrentConfig(config); err != nil {
		log.Printf("Warning: failed to save config: %v", err)
	}

	// Step 10: Save version
	if err := a.configClient.SaveConfigVersion(config.Version); err != nil {
		log.Printf("Warning: failed to save version: %v", err)
	}

	// Step 11: Clean up temp file
	_ = os.Remove(tempConfigPath)

	// Step 12: Report success
	go func() {
		if err := a.configClient.ReportResult(&store.ConfigResultRequest{
			Version:   config.Version,
			Success:   true,
			AppliedAt: time.Now().UTC().Format(time.RFC3339),
		}); err != nil {
			log.Printf("Warning: failed to report config result: %v", err)
		}
	}()

	return nil
}

// rollbackConfig reverts to the previous configuration
func (a *Agent) rollbackConfig() error {
	log.Println("Attempting rollback to previous configuration...")

	prevConfigPath := filepath.Join(a.cfg.DataDirectory, "wg_previous.conf")
	if err := wireguard.RollbackConfig(a.cfg.WireGuardInterface, prevConfigPath); err != nil {
		return fmt.Errorf("rollback failed: %w", err)
	}

	log.Println("Rollback successful")
	return nil
}

// applyExistingConfig tries to apply the last known config on startup
func (a *Agent) applyExistingConfig() {
	config, err := a.configClient.LoadCurrentConfig()
	if err != nil {
		log.Println("No existing config to apply on startup")
		return
	}

	log.Println("Applying existing config from last known state...")

	// Generate and apply config without contacting control plane
	privateKey, err := wireguard.LoadPrivateKey(a.cfg.PrivateKeyPath())
	if err != nil {
		log.Printf("Failed to read private key: %v", err)
		return
	}

	wgConfig := wireguard.GenerateWGConfig(
		wireguard.InterfaceConfig{
			PrivateKey: privateKey,
			Address:    config.Interface.Address,
			ListenPort: config.Interface.ListenPort,
			MTU:        config.Interface.MTU,
			DNS:        config.Interface.DNS,
		},
		convertPeers(config.Peers),
	)

	configPath := filepath.Join(a.cfg.DataDirectory, "wg_startup.conf")
	if err := os.WriteFile(configPath, []byte(wgConfig), 0600); err != nil {
		log.Printf("Failed to write startup config: %v", err)
		return
	}

	if err := wireguard.ApplyConfig(a.cfg.WireGuardInterface, configPath); err != nil {
		log.Printf("Warning: failed to apply existing config on startup: %v", err)
	} else {
		log.Println("Existing config applied successfully")
	}

	// Apply routes
	if len(config.Routes) > 0 {
		routes := make([]routing.RouteConfig, len(config.Routes))
		for i, r := range config.Routes {
			routes[i] = routing.RouteConfig{
				Destination: r.Destination,
				NextHop:     r.NextHop,
				Metric:      r.Metric,
				Type:        r.Type,
			}
		}
		_ = routing.ApplyRoutes(a.cfg.WireGuardInterface, routes)
	}

	_ = os.Remove(configPath)
}

// collectAndReportMetrics collects local metrics and reports to control plane
func (a *Agent) collectAndReportMetrics() {
	sysMetrics, _ := metrics.Collect()

	// Collect WireGuard peer metrics
	peerMetrics, err := metrics.CollectPeerMetrics(a.cfg.WireGuardInterface)
	if err != nil {
		log.Printf("Failed to collect peer metrics: %v", err)
		peerMetrics = []metrics.PeerMetric{}
	}

	// Calculate total transfer
	var totalRx, totalTx int64
	for _, pm := range peerMetrics {
		totalRx += pm.RxBytes
		totalTx += pm.TxBytes
	}

	metricsPayload := map[string]interface{}{
		"system_metrics": sysMetrics,
		"node_metrics": map[string]interface{}{
			"rx_bytes":     totalRx,
			"tx_bytes":     totalTx,
			"peer_count":   len(peerMetrics),
			"active_peers": countActivePeers(peerMetrics),
		},
		"peer_metrics": peerMetrics,
	}

	if err := a.configClient.ReportMetrics(metricsPayload); err != nil {
		log.Printf("Failed to report metrics: %v (will retry later)", err)
	}
}

// runQualityProbes runs ping tests against peer tunnel addresses
func (a *Agent) runQualityProbes() {
	if !a.cfg.QualityProbeEnabled {
		return
	}

	config, err := a.configClient.LoadCurrentConfig()
	if err != nil {
		return
	}

	for _, peer := range config.Peers {
		for _, allowedIP := range peer.AllowedIPs {
			// Only probe /32 addresses (tunnel IPs)
			ip := stripCIDR(allowedIP)
			if ip == "" {
				continue
			}

			result, err := metrics.ProbePeer(ip, a.cfg.QualityProbePackets, a.cfg.QualityProbeTimeout)
			if err != nil {
				continue
			}

			if result.Reachable {
				log.Printf("Peer %s (%s): RTT=%.1fms, loss=%.0f%%",
					peer.NodeName, ip, result.AvgRTT, result.PacketLoss)
			} else {
				log.Printf("Peer %s (%s): unreachable", peer.NodeName, ip)
			}
		}
	}
}

// shutdown performs graceful shutdown
func (a *Agent) shutdown() {
	log.Println("Shutting down agent...")
	// Note: We do NOT bring down the WireGuard interface on agent shutdown
	// This ensures tunnels stay up even if the agent crashes
	log.Println("WireGuard tunnels will remain active")
}

// Helper functions

func convertPeers(peers []store.PeerConfig) []wireguard.PeerConfig {
	result := make([]wireguard.PeerConfig, len(peers))
	for i, p := range peers {
		result[i] = wireguard.PeerConfig{
			PublicKey:           p.PublicKey,
			PresharedKey:        p.PresharedKey,
			Endpoint:            p.Endpoint,
			AllowedIPs:          p.AllowedIPs,
			PersistentKeepalive: p.PersistentKeepalive,
		}
	}
	return result
}

func countActivePeers(peers []metrics.PeerMetric) int {
	count := 0
	for _, p := range peers {
		if p.Status == "ONLINE" {
			count++
		}
	}
	return count
}

func stripCIDR(cidr string) string {
	for i, c := range cidr {
		if c == '/' {
			return cidr[:i]
		}
	}
	return cidr
}

// unused but kept for reference
var _ = json.NewDecoder
var _ = bytes.NewReader
var _ = io.ReadAll
var _ = http.NewRequest
