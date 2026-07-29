package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wiremesh/agent/internal/config"
)

// ConfigClient handles fetching and applying configurations from the control plane
type ConfigClient struct {
	cfg        *config.Config
	httpClient *http.Client
}

// New creates a new config client
func New(cfg *config.Config) *ConfigClient {
	return &ConfigClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// ConfigPayload represents the configuration received from the control plane
type ConfigPayload struct {
	Interface   InterfaceConfig `json:"interface"`
	Peers       []PeerConfig    `json:"peers"`
	Routes      []RouteConfig   `json:"routes"`
	NftRules    []NFTRule       `json:"nft_rules"`
	Version     int64           `json:"version"`
	NetworkName string          `json:"network_name"`
}

type InterfaceConfig struct {
	Address    string   `json:"address"`
	ListenPort int      `json:"listen_port"`
	MTU        int      `json:"mtu"`
	DNS        []string `json:"dns,omitempty"`
}

type PeerConfig struct {
	PublicKey           string   `json:"public_key"`
	PresharedKey        string   `json:"preshared_key,omitempty"`
	Endpoint            string   `json:"endpoint"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive int      `json:"persistent_keepalive"`
	NodeName            string   `json:"node_name"`
}

type RouteConfig struct {
	Destination string `json:"destination"`
	NextHop     string `json:"next_hop"`
	Metric      int    `json:"metric"`
	Type        string `json:"type"`
}

type NFTRule struct {
	Table   string `json:"table"`
	Chain   string `json:"chain"`
	Rule    string `json:"rule"`
	Comment string `json:"comment"`
}

// ConfigResponse represents the config API response
type ConfigResponse struct {
	Version   int64         `json:"version"`
	Config    ConfigPayload `json:"config"`
	Signature string        `json:"signature"`
}

// ConfigResultRequest represents config application result
type ConfigResultRequest struct {
	Version   int64  `json:"version"`
	Success   bool   `json:"success"`
	Error     string `json:"error"`
	AppliedAt string `json:"applied_at"`
}

// Fetch retrieves the latest configuration from the control plane
func (c *ConfigClient) Fetch(currentVersion int64) (*ConfigResponse, error) {
	url := fmt.Sprintf("%s/api/v1/agent/config?version=%d", c.cfg.ServerURL, currentVersion)

	httpReq, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("X-Node-Id", c.cfg.NodeID)
	httpReq.Header.Set("X-Node-Token", c.cfg.NodeToken)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch config: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return nil, nil // Config is up to date
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("config fetch failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var configResp ConfigResponse
	if err := json.Unmarshal(respBody, &configResp); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	return &configResp, nil
}

// SaveCurrentConfig saves the current config to disk
func (c *ConfigClient) SaveCurrentConfig(config *ConfigPayload) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(c.cfg.CurrentConfigPath(), data, 0600); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	return nil
}

// BackupCurrentConfig copies current config to previous
func (c *ConfigClient) BackupCurrentConfig() error {
	currentData, err := os.ReadFile(c.cfg.CurrentConfigPath())
	if err != nil {
		// No current config to backup - that's OK
		return nil
	}

	return os.WriteFile(c.cfg.PreviousConfigPath(), currentData, 0600)
}

// LoadCurrentConfig reads the saved current config
func (c *ConfigClient) LoadCurrentConfig() (*ConfigPayload, error) {
	data, err := os.ReadFile(c.cfg.CurrentConfigPath())
	if err != nil {
		return nil, fmt.Errorf("failed to read config: %w", err)
	}

	var config ConfigPayload
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	return &config, nil
}

// SaveConfigVersion saves the current config version number
func (c *ConfigClient) SaveConfigVersion(version int64) error {
	return os.WriteFile(c.cfg.ConfigVersionPath(), []byte(fmt.Sprintf("%d", version)), 0600)
}

// LoadConfigVersion reads the saved config version
func (c *ConfigClient) LoadConfigVersion() int64 {
	data, err := os.ReadFile(c.cfg.ConfigVersionPath())
	if err != nil {
		return 0
	}
	var version int64
	fmt.Sscanf(string(data), "%d", &version)
	return version
}

// ReportResult sends config application result to the control plane
func (c *ConfigClient) ReportResult(result *ConfigResultRequest) error {
	body, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("failed to marshal result: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/agent/config-result", c.cfg.ServerURL)
	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Node-Id", c.cfg.NodeID)
	httpReq.Header.Set("X-Node-Token", c.cfg.NodeToken)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to send result: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("config result report failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	return nil
}

// CacheMetricsForRetry caches metrics for later transmission when control plane is unavailable
func (c *ConfigClient) CacheMetricsForRetry(metrics interface{}) error {
	data, _ := json.Marshal(metrics)
	cachePath := filepath.Join(c.cfg.DataDirectory, "pending_metrics.json")
	return os.WriteFile(cachePath, data, 0600)
}

// LoadCachedMetrics loads pending metrics
func (c *ConfigClient) LoadCachedMetrics() (interface{}, error) {
	cachePath := filepath.Join(c.cfg.DataDirectory, "pending_metrics.json")
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return nil, err
	}
	var metrics interface{}
	return metrics, json.Unmarshal(data, &metrics)
}

// ClearCachedMetrics removes cached metrics
func (c *ConfigClient) ClearCachedMetrics() error {
	cachePath := filepath.Join(c.cfg.DataDirectory, "pending_metrics.json")
	return os.Remove(cachePath)
}

// ReportMetrics sends metrics to the control plane
func (c *ConfigClient) ReportMetrics(metrics interface{}) error {
	body, err := json.Marshal(metrics)
	if err != nil {
		return fmt.Errorf("failed to marshal metrics: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/agent/metrics", c.cfg.ServerURL)
	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Node-Id", c.cfg.NodeID)
	httpReq.Header.Set("X-Node-Token", c.cfg.NodeToken)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		// Cache for retry
		_ = c.CacheMetricsForRetry(metrics)
		return fmt.Errorf("failed to send metrics: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_ = c.CacheMetricsForRetry(metrics)
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("metrics report failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	// Try to send any cached metrics
	c.retryCachedMetrics()

	return nil
}

func (c *ConfigClient) retryCachedMetrics() {
	cached, err := c.LoadCachedMetrics()
	if err != nil {
		return
	}
	// Retry sending cached metrics
	body, _ := json.Marshal(cached)
	url := fmt.Sprintf("%s/api/v1/agent/metrics", c.cfg.ServerURL)
	httpReq, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Node-Id", c.cfg.NodeID)
	httpReq.Header.Set("X-Node-Token", c.cfg.NodeToken)

	resp, err := c.httpClient.Do(httpReq)
	if err == nil && resp != nil {
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			_ = c.ClearCachedMetrics()
		}
	}
}

// GetServerTime returns the server's current time (for time sync validation)
func (c *ConfigClient) GetServerTime() (time.Time, error) {
	url := fmt.Sprintf("%s/health", c.cfg.ServerURL)
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return time.Time{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var health struct {
		Time string `json:"time"`
	}
	json.Unmarshal(body, &health)

	return time.Parse(time.RFC3339, health.Time)
}
