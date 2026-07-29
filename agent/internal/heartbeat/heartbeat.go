package heartbeat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/wiremesh/agent/internal/config"
)

// HeartbeatClient sends heartbeats to the control plane
type HeartbeatClient struct {
	cfg        *config.Config
	httpClient *http.Client
}

// New creates a new heartbeat client
func New(cfg *config.Config) *HeartbeatClient {
	return &HeartbeatClient{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

// HeartbeatRequest represents the heartbeat payload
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

// HeartbeatResponse represents the heartbeat response
type HeartbeatResponse struct {
	Status       string `json:"status"`
	ServerTime   string `json:"server_time"`
	PollInterval int    `json:"poll_interval"`
}

// Send sends a heartbeat to the control plane
func (h *HeartbeatClient) Send(req *HeartbeatRequest) (*HeartbeatResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal heartbeat: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/agent/heartbeat", h.cfg.ServerURL)
	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Node-Id", h.cfg.NodeID)
	httpReq.Header.Set("X-Node-Token", h.cfg.NodeToken)

	// Retry with backoff
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*2) * time.Second)
		}

		resp, err := h.httpClient.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("failed to send heartbeat: %w", err)
			continue
		}
		defer resp.Body.Close()

		respBody, err := io.ReadAll(resp.Body)
		if err != nil {
			lastErr = fmt.Errorf("failed to read response: %w", err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("heartbeat failed (HTTP %d): %s", resp.StatusCode, string(respBody))
			continue
		}

		var hbResp HeartbeatResponse
		if err := json.Unmarshal(respBody, &hbResp); err != nil {
			return nil, fmt.Errorf("failed to parse response: %w", err)
		}

		return &hbResp, nil
	}

	return nil, fmt.Errorf("heartbeat failed after 3 attempts: %w", lastErr)
}
