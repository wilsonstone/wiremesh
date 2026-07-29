package ipam

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"sync"
)

// IPAM manages IP address allocation for WireGuard tunnel networks
type IPAM struct {
	db *sql.DB
	mu sync.Mutex
}

// New creates a new IPAM instance
func New(db *sql.DB) *IPAM {
	return &IPAM{db: db}
}

// AllocateIPv4 allocates the next available IPv4 from the network's tunnel CIDR
func (i *IPAM) AllocateIPv4(ctx context.Context, tenantID, networkID string) (string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	// Get the network's tunnel CIDR
	var cidrStr string
	err := i.db.QueryRowContext(ctx,
		`SELECT tunnel_cidr_ipv4::text FROM networks WHERE id = $1 AND tenant_id = $2`,
		networkID, tenantID).Scan(&cidrStr)
	if err != nil {
		return "", fmt.Errorf("failed to get network CIDR: %w", err)
	}

	_, ipNet, err := net.ParseCIDR(cidrStr)
	if err != nil {
		return "", fmt.Errorf("invalid CIDR: %w", err)
	}

	// Get all already allocated addresses
	rows, err := i.db.QueryContext(ctx,
		`SELECT address::text FROM ip_allocations WHERE network_id = $1 AND address_family = 4 AND status = 'ALLOCATED'`,
		networkID)
	if err != nil {
		return "", fmt.Errorf("failed to query allocations: %w", err)
	}
	defer rows.Close()

	allocated := make(map[string]bool)
	for rows.Next() {
		var addr string
		if err := rows.Scan(&addr); err != nil {
			return "", fmt.Errorf("failed to scan allocation: %w", err)
		}
		allocated[addr] = true
	}
	// Strip /32 suffix
	cleanAllocated := make(map[string]bool)
	for k := range allocated {
		cleanAllocated[strings.Split(k, "/")[0]] = true
	}

	// Calculate the network and broadcast addresses to skip
	ipNetIP := ipNet.IP
	ipMask := ipNet.Mask
 Ones, _ := ipMask.Size()

	// Calculate first usable and last usable
	 networkInt := ipToInt(ipNetIP)
	 mask := uint64(1)<<uint(32-Ones) - 1
	 broadcast := networkInt | mask

	// Skip network address (.0) and broadcast (.255 for /24)
	// For /31 and /32, use the addresses directly
	 Ones2 := Ones
	 var startInt uint64
	 var endInt uint64
	 if Ones2 <= 30 {
	 	startInt = networkInt + 1
	 	endInt = broadcast - 1
	 } else {
	 	startInt = networkInt
	 	endInt = networkInt
	 }

	 for addr := startInt; addr <= endInt; addr++ {
	 	ipStr := intToIP(addr).String()
	 	if !cleanAllocated[ipStr] {
	 		// Found a free address
	 		allocStr := ipStr + "/32"

	 		// Insert allocation record
	 		_, err = i.db.ExecContext(ctx,
	 			`INSERT INTO ip_allocations (tenant_id, network_id, pool_id, address, address_family, status)
	 		 VALUES ($1, $2, NULL, $3, 4, 'ALLOCATED')`,
	 			tenantID, networkID, allocStr)
	 		if err != nil {
	 			return "", fmt.Errorf("failed to insert allocation: %w", err)
	 		}
	 		return allocStr, nil
	 	}
	 }

	 return "", fmt.Errorf("no available addresses in CIDR %s", cidrStr)
}

// AllocateIPv4Fixed allocates a specific IPv4 address (manual assignment)
func (i *IPAM) AllocateIPv4Fixed(ctx context.Context, tenantID, networkID, address string) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	// Check if already allocated
	var existing string
	err := i.db.QueryRowContext(ctx,
		`SELECT address::text FROM ip_allocations WHERE network_id = $1 AND address = $2 AND status = 'ALLOCATED'`,
		networkID, address).Scan(&existing)
	if err == nil {
		return fmt.Errorf("address %s is already allocated", address)
	}
	if err != sql.ErrNoRows {
		return fmt.Errorf("failed to check allocation: %w", err)
	}

	_, err = i.db.ExecContext(ctx,
		`INSERT INTO ip_allocations (tenant_id, network_id, pool_id, address, address_family, status)
		 VALUES ($1, $2, NULL, $3, 4, 'ALLOCATED')`,
		tenantID, networkID, address)
	if err != nil {
		return fmt.Errorf("failed to insert allocation: %w", err)
	}

	return nil
}

// ReleaseIPv4 releases an allocated IPv4 address
func (i *IPAM) ReleaseIPv4(ctx context.Context, networkID, address string) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	result, err := i.db.ExecContext(ctx,
		`UPDATE ip_allocations SET status = 'RELEASED', released_at = NOW()
		 WHERE network_id = $1 AND address = $2 AND status = 'ALLOCATED'`,
		networkID, address)
	if err != nil {
		return fmt.Errorf("failed to release address: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("address %s not found or already released", address)
	}

	return nil
}

// GetAllocated returns all allocated addresses for a network
func (i *IPAM) GetAllocated(ctx context.Context, networkID string) ([]string, error) {
	rows, err := i.db.QueryContext(ctx,
		`SELECT address::text FROM ip_allocations WHERE network_id = $1 AND status = 'ALLOCATED' ORDER BY address`,
		networkID)
	if err != nil {
		return nil, fmt.Errorf("failed to query allocations: %w", err)
	}
	defer rows.Close()

	var addrs []string
	for rows.Next() {
		var addr string
		if err := rows.Scan(&addr); err != nil {
			return nil, fmt.Errorf("failed to scan: %w", err)
		}
		addrs = append(addrs, addr)
	}

	return addrs, nil
}

// CheckConflict checks if a CIDR conflicts with existing allocations or site LAN CIDRs
func (i *IPAM) CheckConflict(ctx context.Context, tenantID, networkID, cidr string) (bool, string, error) {
	_, newNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return false, "", fmt.Errorf("invalid CIDR: %w", err)
	}

	// Check against all site local CIDRs in the network
	rows, err := i.db.QueryContext(ctx,
		`SELECT name, local_cidrs FROM sites WHERE network_id = $1 AND tenant_id = $2`,
		networkID, tenantID)
	if err != nil {
		return false, "", fmt.Errorf("failed to query sites: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var siteName string
		var cidrs []string
		if err := rows.Scan(&siteName, &cidrs); err != nil {
			return false, "", fmt.Errorf("failed to scan site: %w", err)
		}
		for _, c := range cidrs {
			_, existingNet, err := net.ParseCIDR(c)
			if err != nil {
				continue
			}
			if cidrOverlap(newNet, existingNet) {
				return true, fmt.Sprintf("CIDR %s conflicts with site %s CIDR %s", cidr, siteName, c), nil
			}
		}
	}

	// Check tunnel CIDR
	var tunnelCIDR string
	err = i.db.QueryRowContext(ctx,
		`SELECT tunnel_cidr_ipv4::text FROM networks WHERE id = $1 AND tenant_id = $2`,
		networkID, tenantID).Scan(&tunnelCIDR)
	if err == nil {
		_, tunnelNet, _ := net.ParseCIDR(tunnelCIDR)
		if tunnelNet != nil && cidrOverlap(newNet, tunnelNet) {
			return true, fmt.Sprintf("CIDR %s conflicts with tunnel CIDR %s", cidr, tunnelCIDR), nil
		}
	}

	return false, "", nil
}

// GetPoolUtilization returns utilization stats for a network's IP pool
func (i *IPAM) GetPoolUtilization(ctx context.Context, networkID string) (total, used int, err error) {
	var cidrStr string
	err = i.db.QueryRowContext(ctx,
		`SELECT tunnel_cidr_ipv4::text FROM networks WHERE id = $1`,
		networkID).Scan(&cidrStr)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get network CIDR: %w", err)
	}

	_, ipNet, err := net.ParseCIDR(cidrStr)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid CIDR: %w", err)
	}

	ones, bits := ipNet.Mask.Size()
	total = (1 << (bits - ones))
	if total > 2 {
		total -= 2 // network + broadcast
	}

	err = i.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ip_allocations WHERE network_id = $1 AND status = 'ALLOCATED'`,
		networkID).Scan(&used)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to count allocations: %w", err)
	}

	return total, used, nil
}

// Helper functions

func ipToInt(ip net.IP) uint64 {
	if len(ip) == 16 {
		return binary.BigEndian.Uint64(ip[12:16])
	}
	return uint64(binary.BigEndian.Uint32(ip))
}

func intToIP(n uint64) net.IP {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(n))
	return net.IP(b)
}

func cidrOverlap(n1, n2 *net.IPNet) bool {
	return n1.Contains(n2.IP) || n2.Contains(n1.IP)
}
