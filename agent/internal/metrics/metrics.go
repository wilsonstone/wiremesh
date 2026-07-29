package metrics

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// SystemMetrics represents system resource metrics
type SystemMetrics struct {
	CPUUsage    float32 `json:"cpu_usage"`
	MemoryUsage float32 `json:"memory_usage"`
	LoadAvg     float32 `json:"load_avg"`
	Hostname    string  `json:"hostname"`
	OS          string  `json:"operating_system"`
}

// Collect gathers system metrics
func Collect() (*SystemMetrics, error) {
	m := &SystemMetrics{}

	// Get hostname
	if hostname, err := os.Hostname(); err == nil {
		m.Hostname = hostname
	}
	m.OS = runtime.GOOS

	// CPU usage (simplified - from /proc/stat on Linux)
	m.CPUUsage = getCPUUsage()

	// Memory usage (from /proc/meminfo on Linux)
	m.MemoryUsage = getMemoryUsage()

	// Load average (from /proc/loadavg or uptime on Linux)
	m.LoadAvg = getLoadAvg()

	return m, nil
}

// getCPUUsage returns CPU usage as percentage (0-100)
// On Linux, reads /proc/stat
func getCPUUsage() float32 {
	// Simplified: use load average as a proxy
	// In production, parse /proc/stat for accurate CPU usage
	load := getLoadAvg()
	if load > 100 {
		return 100
	}
	return load
}

// getMemoryUsage returns memory usage as percentage (0-100)
func getMemoryUsage() float32 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}

	lines := strings.Split(string(data), "\n")
	var memTotal, memAvailable int64

	for _, line := range lines {
		if strings.HasPrefix(line, "MemTotal:") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				memTotal, _ = strconv.ParseInt(parts[1], 10, 64)
			}
		}
		if strings.HasPrefix(line, "MemAvailable:") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				memAvailable, _ = strconv.ParseInt(parts[1], 10, 64)
			}
		}
	}

	if memTotal == 0 {
		return 0
	}

	used := memTotal - memAvailable
	return float32(float64(used) / float64(memTotal) * 100)
}

// getLoadAvg returns the 1-minute load average
func getLoadAvg() float32 {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}

	parts := strings.Fields(string(data))
	if len(parts) >= 1 {
		load, err := strconv.ParseFloat(parts[0], 32)
		if err == nil {
			return float32(load)
		}
	}
	return 0
}

// PeerMetric represents metrics for a single WireGuard peer
type PeerMetric struct {
	PublicKey       string  `json:"public_key"`
	RxBytes         int64   `json:"rx_bytes"`
	TxBytes         int64   `json:"tx_bytes"`
	LatestHandshake int64   `json:"latest_handshake"`
	Endpoint        string  `json:"endpoint"`
	EstimatedRTT    float32 `json:"estimated_rtt"`
	PacketLoss      float32 `json:"packet_loss"`
	Status          string  `json:"status"`
}

// CollectPeerMetrics collects WireGuard peer metrics using wg show
func CollectPeerMetrics(interfaceName string) ([]PeerMetric, error) {
	cmd := exec.Command("wg", "show", interfaceName, "dump")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get wg dump: %w", err)
	}

	return parseWGDump(string(output)), nil
}

// parseWGDump parses `wg show <iface> dump` output
// Format:
// Line 1: interface data (private_key, public_key, listen_port, fwmark)
// Subsequent lines: peer data (public_key, preshared_key, endpoint, allowed_ips, latest_handshake, rx_bytes, tx_bytes, persistent_keepalive)
func parseWGDump(output string) []PeerMetric {
	var peers []PeerMetric
	lines := strings.Split(output, "\n")

	// Skip first line (interface data)
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 8 {
			continue
		}

		var rx, tx, handshake int64
		rx, _ = strconv.ParseInt(parts[5], 10, 64)
		tx, _ = strconv.ParseInt(parts[6], 10, 64)
		handshake, _ = strconv.ParseInt(parts[4], 10, 64)

		status := "NO_HANDSHAKE"
		if handshake > 0 {
			if time.Since(time.Unix(handshake, 0)) < 3*time.Minute {
				status = "ONLINE"
			} else {
				status = "DEGRADED"
			}
		}

		peers = append(peers, PeerMetric{
			PublicKey:       parts[0],
			RxBytes:         rx,
			TxBytes:         tx,
			LatestHandshake: handshake,
			Endpoint:        parts[2],
			Status:          status,
		})
	}

	return peers
}

// QualityResult represents the result of a quality probe
type QualityResult struct {
	Reachable           bool    `json:"reachable"`
	PacketLoss          float32 `json:"packet_loss"`
	MinRTT              float32 `json:"min_rtt"`
	AvgRTT              float32 `json:"avg_rtt"`
	MaxRTT              float32 `json:"max_rtt"`
	Jitter              float32 `json:"jitter"`
	ConsecutiveFailures int     `json:"consecutive_failures"`
}

// ProbePeer sends ping packets to a peer's tunnel address
func ProbePeer(targetIP string, packets int, timeoutSec int) (*QualityResult, error) {
	if packets <= 0 {
		packets = 3
	}
	if timeoutSec <= 0 {
		timeoutSec = 2
	}

	result := &QualityResult{}

	// Use ping command with safe arguments
	args := []string{
		"-c", strconv.Itoa(packets),
		"-W", strconv.Itoa(timeoutSec),
		"-q", // quiet output
		targetIP,
	}

	cmd := exec.Command("ping", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		result.Reachable = false
		result.PacketLoss = 100
		return result, nil
	}

	// Parse ping output
	result.Reachable = true
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "packet loss") {
			// Parse "3 packets transmitted, 3 received, 0% packet loss"
			if lossStr := extractPercent(line); lossStr != "" {
				loss, _ := strconv.ParseFloat(lossStr, 32)
				result.PacketLoss = float32(loss)
			}
		}
		if strings.Contains(line, "rtt") || strings.Contains(line, "round-trip") {
			// Parse "rtt min/avg/max/mdev = 1.234/2.345/3.456/0.567 ms"
			result.MinRTT = extractRTTValue(line, 0)
			result.AvgRTT = extractRTTValue(line, 1)
			result.MaxRTT = extractRTTValue(line, 2)
			result.Jitter = extractRTTValue(line, 3)
		}
	}

	return result, nil
}

func extractPercent(line string) string {
	idx := strings.Index(line, "%")
	if idx < 0 {
		return ""
	}
	// Find the number before %
	start := idx - 1
	for start >= 0 && (line[start] >= '0' && line[start] <= '9' || line[start] == '.') {
		start--
	}
	return line[start+1 : idx]
}

func extractRTTValue(line string, index int) float32 {
	// Find "=" sign
	idx := strings.Index(line, "=")
	if idx < 0 {
		return 0
	}
	valuesStr := strings.TrimSpace(line[idx+1:])
	// Remove "ms" suffix
	valuesStr = strings.ReplaceAll(valuesStr, "ms", "")
	parts := strings.Split(valuesStr, "/")
	if index < len(parts) {
		val, _ := strconv.ParseFloat(strings.TrimSpace(parts[index]), 32)
		return float32(val)
	}
	return 0
}
