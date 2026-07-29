package wireguard

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// KeyPair represents a WireGuard key pair
type KeyPair struct {
	PrivateKey string
	PublicKey  string
}

// GenerateKeyPair generates a new WireGuard key pair
// Uses wg command if available, otherwise falls back to manual generation
func GenerateKeyPair() (*KeyPair, error) {
	// Try using wg command first
	if _, err := exec.LookPath("wg"); err == nil {
		return generateWithWG()
	}

	// Fallback: generate manually using Curve25519
	return generateManual()
}

func generateWithWG() (*KeyPair, error) {
	// Generate private key
	privCmd := exec.Command("wg", "genkey")
	privOut, err := privCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	privateKey := strings.TrimSpace(string(privOut))
	if privateKey == "" {
		return nil, fmt.Errorf("empty private key")
	}

	// Generate public key from private key
	pubCmd := exec.Command("wg", "pubkey")
	pubCmd.Stdin = strings.NewReader(privateKey)
	pubOut, err := pubCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to generate public key: %w", err)
	}

	publicKey := strings.TrimSpace(string(pubOut))
	if publicKey == "" {
		return nil, fmt.Errorf("empty public key")
	}

	return &KeyPair{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
	}, nil
}

func generateManual() (*KeyPair, error) {
	// Generate a Curve25519 private key
	// WireGuard uses Curve25519 for key exchange
	privateKeyBytes := make([]byte, 32)
	if _, err := rand.Read(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("failed to generate random bytes: %w", err)
	}

	// Clamp the private key per Curve25519 spec
	privateKeyBytes[0] &= 248
	privateKeyBytes[31] &= 127
	privateKeyBytes[31] |= 64

	privateKey := base64.StdEncoding.EncodeToString(privateKeyBytes)

	// For public key, we need to do scalar multiplication
	// Since we can't import curve25519 without adding a dependency,
	// we'll use the wg command or fail gracefully
	if _, err := exec.LookPath("wg"); err != nil {
		return nil, fmt.Errorf("wg command not found and manual key generation requires curve25519 support")
	}

	// Use wg to derive public key
	pubCmd := exec.Command("wg", "pubkey")
	pubCmd.Stdin = strings.NewReader(privateKey)
	pubOut, err := pubCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to generate public key: %w", err)
	}

	publicKey := strings.TrimSpace(string(pubOut))

	return &KeyPair{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
	}, nil
}

// SavePrivateKey saves the private key to file with 0600 permissions
func SavePrivateKey(path, privateKey string) error {
	return os.WriteFile(path, []byte(privateKey), 0600)
}

// LoadPrivateKey reads the private key from file
func LoadPrivateKey(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read private key: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// LoadPublicKey reads the public key from file
func LoadPublicKey(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read public key: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// GeneratePresharedKey generates a random preshared key
func GeneratePresharedKey() (string, error) {
	if _, err := exec.LookPath("wg"); err == nil {
		cmd := exec.Command("wg", "genpsk")
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("failed to generate PSK: %w", err)
		}
		return strings.TrimSpace(string(out)), nil
	}

	// Fallback
	psk := make([]byte, 32)
	if _, err := rand.Read(psk); err != nil {
		return "", fmt.Errorf("failed to generate PSK: %w", err)
	}
	return base64.StdEncoding.EncodeToString(psk), nil
}

// ValidatePublicKey checks if a string is a valid WireGuard public key
func ValidatePublicKey(key string) bool {
	if len(key) != 44 {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(key)
	return err == nil
}

// ConfigSection represents a section in WireGuard config
type ConfigSection struct {
	Name    string
	Values  map[string]string
}

// GenerateWGConfig generates WireGuard configuration text from a ConfigPayload
func GenerateWGConfig(interfaceConfig InterfaceConfig, peers []PeerConfig) string {
	var sb strings.Builder

	// [Interface] section
	sb.WriteString("[Interface]\n")
	sb.WriteString(fmt.Sprintf("PrivateKey = %s\n", interfaceConfig.PrivateKey))
	sb.WriteString(fmt.Sprintf("Address = %s\n", interfaceConfig.Address))
	sb.WriteString(fmt.Sprintf("ListenPort = %d\n", interfaceConfig.ListenPort))
	sb.WriteString(fmt.Sprintf("MTU = %d\n", interfaceConfig.MTU))
	if len(interfaceConfig.DNS) > 0 {
		sb.WriteString(fmt.Sprintf("DNS = %s\n", strings.Join(interfaceConfig.DNS, ", ")))
	}
	sb.WriteString("\n")

	// [Peer] sections
	for _, peer := range peers {
		sb.WriteString("[Peer]\n")
		sb.WriteString(fmt.Sprintf("PublicKey = %s\n", peer.PublicKey))
		if peer.PresharedKey != "" {
			sb.WriteString(fmt.Sprintf("PresharedKey = %s\n", peer.PresharedKey))
		}
		if peer.Endpoint != "" {
			sb.WriteString(fmt.Sprintf("Endpoint = %s\n", peer.Endpoint))
		}
		if len(peer.AllowedIPs) > 0 {
			sb.WriteString(fmt.Sprintf("AllowedIPs = %s\n", strings.Join(peer.AllowedIPs, ", ")))
		}
		sb.WriteString(fmt.Sprintf("PersistentKeepalive = %d\n", peer.PersistentKeepalive))
		sb.WriteString("\n")
	}

	return sb.String()
}

// InterfaceConfig represents the Interface section
type InterfaceConfig struct {
	PrivateKey string
	Address    string
	ListenPort int
	MTU        int
	DNS        []string
}

// PeerConfig represents a Peer section
type PeerConfig struct {
	PublicKey           string
	PresharedKey        string
	Endpoint            string
	AllowedIPs          []string
	PersistentKeepalive int
}

// ValidateConfig performs basic syntax validation of the generated config
func ValidateConfig(config string) error {
	if !strings.Contains(config, "[Interface]") {
		return fmt.Errorf("missing [Interface] section")
	}
	if !strings.Contains(config, "PrivateKey") {
		return fmt.Errorf("missing PrivateKey")
	}
	if !strings.Contains(config, "Address") {
		return fmt.Errorf("missing Address")
	}

	// Check for invalid characters
	if strings.Contains(config, "\x00") {
		return fmt.Errorf("config contains null bytes")
	}

	return nil
}

// ApplyConfig applies WireGuard configuration using wg-quick
func ApplyConfig(interfaceName, configPath string) error {
	// Write config to /etc/wireguard/<iface>.conf
	wgConfPath := fmt.Sprintf("/etc/wireguard/%s.conf", interfaceName)

	// Read generated config
	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read config: %w", err)
	}

	// Write to WireGuard config path
	if err := os.WriteFile(wgConfPath, data, 0600); err != nil {
		return fmt.Errorf("failed to write WireGuard config: %w", err)
	}

	// Stop existing interface if running
	stopCmd := exec.Command("wg-quick", "down", interfaceName)
	_ = stopCmd.Run() // Ignore errors if not running

	// Start with new config
	startCmd := exec.Command("wg-quick", "up", interfaceName)
	output, err := startCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to apply WireGuard config: %w, output: %s", err, string(output))
	}

	return nil
}

// RollbackConfig reverts to previous configuration
func RollbackConfig(interfaceName, previousConfigPath string) error {
	if _, err := os.Stat(previousConfigPath); err != nil {
		return fmt.Errorf("no previous config to rollback to: %w", err)
	}

	// Copy previous config to active
	data, err := os.ReadFile(previousConfigPath)
	if err != nil {
		return fmt.Errorf("failed to read previous config: %w", err)
	}

	wgConfPath := fmt.Sprintf("/etc/wireguard/%s.conf", interfaceName)
	if err := os.WriteFile(wgConfPath, data, 0600); err != nil {
		return fmt.Errorf("failed to write rollback config: %w", err)
	}

	// Restart interface
	stopCmd := exec.Command("wg-quick", "down", interfaceName)
	_ = stopCmd.Run()

	startCmd := exec.Command("wg-quick", "up", interfaceName)
	output, err := startCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to apply rollback config: %w, output: %s", err, string(output))
	}

	return nil
}

// GetInterfaceStatus returns the current WireGuard interface status
func GetInterfaceStatus(interfaceName string) (map[string]interface{}, error) {
	cmd := exec.Command("wg", "show", interfaceName)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get interface status: %w", err)
	}

	return parseWGShow(string(output)), nil
}

// GetPeerStatus returns status of all peers
func GetPeerStatus(interfaceName string) ([]map[string]interface{}, error) {
	cmd := exec.Command("wg", "show", interfaceName, "latest-handshakes")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	return parseWGHandshakes(string(output)), nil
}

// GetPeerTransfer returns transfer stats for peers
func GetPeerTransfer(interfaceName string) (map[string]int64, error) {
	cmd := exec.Command("wg", "show", interfaceName, "transfer")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	result := make(map[string]int64)
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 3 {
			var rx, tx int64
			fmt.Sscanf(parts[1], "%d", &rx)
			fmt.Sscanf(parts[2], "%d", &tx)
			result[parts[0]+"_rx"] = rx
			result[parts[0]+"_tx"] = tx
		}
	}

	return result, nil
}

func parseWGShow(output string) map[string]interface{} {
	result := make(map[string]interface{})
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			result[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
		}
	}
	return result
}

func parseWGHandshakes(output string) []map[string]interface{} {
	var peers []map[string]interface{}
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			var timestamp int64
			fmt.Sscanf(parts[1], "%d", &timestamp)
			peers = append(peers, map[string]interface{}{
				"public_key":          parts[0],
				"latest_handshake":   timestamp,
			})
		}
	}
	return peers
}
