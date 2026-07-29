package routing

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
)

// RouteConfig represents a route to apply
type RouteConfig struct {
	Destination string
	NextHop     string
	Metric      int
	Type        string
}

// ApplyRoutes applies system routes for WireGuard tunnel
func ApplyRoutes(interfaceName string, routes []RouteConfig) error {
	for _, route := range routes {
		if err := addRoute(interfaceName, route); err != nil {
			return fmt.Errorf("failed to add route %s: %w", route.Destination, err)
		}
	}
	return nil
}

// addRoute adds a single route using ip command
func addRoute(interfaceName string, route RouteConfig) error {
	// Validate destination CIDR
	_, _, err := net.ParseCIDR(route.Destination)
	if err != nil {
		return fmt.Errorf("invalid CIDR %s: %w", route.Destination, err)
	}

	// Build route command arguments (no shell injection - using exec.Command with args)
	args := []string{"route", "add", route.Destination}

	if route.NextHop != "" {
		ip := net.ParseIP(strings.Split(route.NextHop, "/")[0])
		if ip == nil {
			return fmt.Errorf("invalid next hop: %s", route.NextHop)
		}
		args = append(args, "via", ip.String())
	}

	args = append(args, "dev", interfaceName)

	if route.Metric > 0 {
		args = append(args, "metric", fmt.Sprintf("%d", route.Metric))
	}

	cmd := exec.Command("ip", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Route may already exist
		if strings.Contains(string(output), "File exists") {
			return nil
		}
		return fmt.Errorf("ip route failed: %s", string(output))
	}

	return nil
}

// RemoveRoutes removes all routes for an interface
func RemoveRoutes(interfaceName string) error {
	cmd := exec.Command("ip", "route", "flush", "dev", interfaceName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to flush routes: %s", string(output))
	}
	return nil
}

// EnableForwarding enables IP forwarding in the kernel
func EnableForwarding(ipv6 bool) error {
	file := "/proc/sys/net/ipv4/ip_forward"
	if ipv6 {
		file = "/proc/sys/net/ipv6/conf/all/forwarding"
	}

	cmd := exec.Command("sysctl", "-w", fmt.Sprintf("%s=1", strings.ReplaceAll(strings.ReplaceAll(file, "/proc/sys/", ""), "/", ".")))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to enable forwarding: %s", string(output))
	}
	return nil
}

// IsForwardingEnabled checks if IP forwarding is enabled
func IsForwardingEnabled() bool {
	cmd := exec.Command("cat", "/proc/sys/net/ipv4/ip_forward")
	output, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(output)) == "1"
}

// GetCurrentRoutes returns current routes for the WireGuard interface
func GetCurrentRoutes(interfaceName string) ([]RouteConfig, error) {
	cmd := exec.Command("ip", "route", "show", "dev", interfaceName)
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var routes []RouteConfig
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 1 {
			routes = append(routes, RouteConfig{
				Destination: parts[0],
				Type:        "CONNECTED",
			})
		}
	}
	return routes, nil
}
