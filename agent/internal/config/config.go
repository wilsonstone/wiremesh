package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds the agent configuration
type Config struct {
	ServerURL              string `yaml:"server_url"`
	NodeID                 string `yaml:"node_id"`
	NodeToken              string `yaml:"node_token"`
	PollIntervalSeconds    int    `yaml:"poll_interval_seconds"`
	HeartbeatInterval      int    `yaml:"heartbeat_interval_seconds"`
	DataDirectory          string `yaml:"data_directory"`
	LogLevel               string `yaml:"log_level"`
	WireGuardInterface     string `yaml:"wireguard_interface"`
	WireGuardConfigPath    string `yaml:"wireguard_config_path"`
	EnrollmentToken        string `yaml:"enrollment_token"`
	MetricsInterval        int    `yaml:"metrics_interval_seconds"`
	QualityProbeEnabled    bool   `yaml:"quality_probe_enabled"`
	QualityProbeInterval   int    `yaml:"quality_probe_interval_seconds"`
	QualityProbePackets    int    `yaml:"quality_probe_packets"`
	QualityProbeTimeout    int    `yaml:"quality_probe_timeout_seconds"`
	PersistentKeepalive    int    `yaml:"persistent_keepalive_seconds"`
	EndpointRefreshSeconds int    `yaml:"endpoint_refresh_seconds"`
}

// Default returns a config with default values
func Default() *Config {
	return &Config{
		ServerURL:              "",
		NodeID:                 "",
		NodeToken:              "",
		PollIntervalSeconds:    10,
		HeartbeatInterval:      30,
		DataDirectory:          "/var/lib/wiremesh-agent",
		LogLevel:               "info",
		WireGuardInterface:     "wg0",
		WireGuardConfigPath:    "/etc/wireguard",
		MetricsInterval:        60,
		QualityProbeEnabled:    true,
		QualityProbeInterval:   60,
		QualityProbePackets:    3,
		QualityProbeTimeout:    2,
		PersistentKeepalive:    25,
		EndpointRefreshSeconds: 60,
	}
}

// Load reads configuration from file and environment
func Load(configPath string) (*Config, error) {
	cfg := Default()

	// Try to load from file
	if configPath != "" {
		if _, err := os.Stat(configPath); err == nil {
			data, err := os.ReadFile(configPath)
			if err != nil {
				return nil, fmt.Errorf("failed to read config file: %w", err)
			}
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("failed to parse config file: %w", err)
			}
		}
	}

	// Override with environment variables
	if v := os.Getenv("WIREMESH_SERVER_URL"); v != "" {
		cfg.ServerURL = v
	}
	if v := os.Getenv("WIREMESH_NODE_ID"); v != "" {
		cfg.NodeID = v
	}
	if v := os.Getenv("WIREMESH_NODE_TOKEN"); v != "" {
		cfg.NodeToken = v
	}
	if v := os.Getenv("WIREMESH_ENROLLMENT_TOKEN"); v != "" {
		cfg.EnrollmentToken = v
	}
	if v := os.Getenv("WIREMESH_DATA_DIR"); v != "" {
		cfg.DataDirectory = v
	}

	// Validate
	if cfg.ServerURL == "" {
		return nil, fmt.Errorf("server_url is required")
	}

	// Ensure data directory exists
	if err := os.MkdirAll(cfg.DataDirectory, 0700); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	return cfg, nil
}

// PrivateKeyPath returns the path to the local private key
func (c *Config) PrivateKeyPath() string {
	return filepath.Join(c.DataDirectory, "private_key")
}

// PublicKeyPath returns the path to the local public key
func (c *Config) PublicKeyPath() string {
	return filepath.Join(c.DataDirectory, "public_key")
}

// CurrentConfigPath returns the path to the current config version
func (c *Config) CurrentConfigPath() string {
	return filepath.Join(c.DataDirectory, "current_config.json")
}

// PreviousConfigPath returns the path to the previous config version
func (c *Config) PreviousConfigPath() string {
	return filepath.Join(c.DataDirectory, "previous_config.json")
}

// ConfigVersionPath returns the path to the config version file
func (c *Config) ConfigVersionPath() string {
	return filepath.Join(c.DataDirectory, "config_version")
}

// CredentialsPath returns the path to the credentials file
func (c *Config) CredentialsPath() string {
	return filepath.Join(c.DataDirectory, "credentials.json")
}

// SaveCredentials saves node credentials to disk
func (c *Config) SaveCredentials(nodeID, nodeToken string) error {
	creds := map[string]string{
		"node_id":    nodeID,
		"node_token": nodeToken,
	}

	data, err := yaml.Marshal(creds)
	if err != nil {
		return err
	}

	credsPath := c.CredentialsPath()
	if err := os.WriteFile(credsPath, data, 0600); err != nil {
		return err
	}

	c.NodeID = nodeID
	c.NodeToken = nodeToken
	return nil
}

// LoadCredentials loads saved credentials
func (c *Config) LoadCredentials() error {
	data, err := os.ReadFile(c.CredentialsPath())
	if err != nil {
		return err
	}

	var creds map[string]string
	if err := yaml.Unmarshal(data, &creds); err != nil {
		return err
	}

	c.NodeID = creds["node_id"]
	c.NodeToken = creds["node_token"]
	return nil
}

// HasCredentials checks if credentials exist
func (c *Config) HasCredentials() bool {
	_, err := os.Stat(c.CredentialsPath())
	return err == nil
}

// ParseInt helper
func ParseInt(s string, def int) int {
	if i, err := strconv.Atoi(s); err == nil {
		return i
	}
	return def
}

// SanitizePath prevents path traversal
func SanitizePath(path string) string {
	// Remove any .. components
	clean := filepath.Clean(path)
	if strings.Contains(clean, "..") {
		return ""
	}
	return clean
}
