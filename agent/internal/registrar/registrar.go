package registrar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/wiremesh/agent/internal/config"
	"github.com/wiremesh/agent/internal/wireguard"
)

// Registrar handles node enrollment with the control plane
type Registrar struct {
	cfg        *config.Config
	httpClient *http.Client
}

// New creates a new Registrar
func New(cfg *config.Config) *Registrar {
	return &Registrar{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// EnrollRequest represents the enrollment request payload
type EnrollRequest struct {
	EnrollmentToken string          `json:"enrollment_token"`
	PublicKey       string          `json:"public_key"`
	Hostname        string          `json:"hostname"`
	OS              string          `json:"operating_system"`
	Arch            string          `json:"architecture"`
	AgentVersion    string          `json:"agent_version"`
	ListenPort      int             `json:"listen_port"`
	Supports        map[string]bool `json:"supports"`
	PrivateAddrs    []string        `json:"private_addresses"`
}

// EnrollResponse represents the enrollment response
type EnrollResponse struct {
	NodeID       string `json:"node_id"`
	NodeToken    string `json:"node_token"`
	TunnelIPv4   string `json:"tunnel_ipv4"`
	NetworkID    string `json:"network_id"`
	PollInterval int    `json:"poll_interval_seconds"`
}

// Enroll performs the enrollment process
func (r *Registrar) Enroll(keyPair *wireguard.KeyPair) (*EnrollResponse, error) {
	hostname, _ := getHostname()
	privateAddrs := getPrivateAddresses()

	req := EnrollRequest{
		EnrollmentToken: r.cfg.EnrollmentToken,
		PublicKey:       keyPair.PublicKey,
		Hostname:        hostname,
		OS:              runtime.GOOS,
		Arch:            runtime.GOARCH,
		AgentVersion:    "0.1.0",
		ListenPort:      51820,
		Supports: map[string]bool{
			"forwarding": true,
			"nftables":   IsAvailable(), // check if nft is available
			"ipv6":       false,
		},
		PrivateAddrs: privateAddrs,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal enroll request: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/agent/enroll", r.cfg.ServerURL)
	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := r.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send enroll request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("enrollment failed (HTTP %d): %s", resp.StatusCode, string(respBody))
	}

	var enrollResp EnrollResponse
	if err := json.Unmarshal(respBody, &enrollResp); err != nil {
		return nil, fmt.Errorf("failed to parse enrollment response: %w", err)
	}

	return &enrollResp, nil
}

// IsAvailable checks if nftables is available on the system
func IsAvailable() bool {
	_, err := exec.LookPath("nft")
	return err == nil
}

func getHostname() (string, error) {
	return os.Hostname()
}

func getPrivateAddresses() []string {
	var addrs []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return addrs
	}
	for _, iface := range ifaces {
		// Skip loopback and down interfaces
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}
		ifaceAddrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range ifaceAddrs {
			if ipNet, ok := addr.(*net.IPNet); ok {
				// Only include private IPv4 addresses
				if ipNet.IP.To4() != nil && ipNet.IP.IsPrivate() {
					addrs = append(addrs, ipNet.IP.String())
				}
			}
		}
	}
	return addrs
}
