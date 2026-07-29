package ipam

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func getTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires TEST_DATABASE_URL environment variable")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("failed to connect to test DB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func setupTestSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	schema := `
	CREATE TABLE IF NOT EXISTS networks (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		name TEXT NOT NULL,
		tunnel_cidr_ipv4 INET
	);
	CREATE TABLE IF NOT EXISTS ip_allocations (
		id UUID DEFAULT gen_random_uuid() PRIMARY KEY,
		tenant_id UUID NOT NULL,
		network_id UUID NOT NULL REFERENCES networks(id),
		pool_id UUID,
		address INET NOT NULL,
		address_family SMALLINT NOT NULL DEFAULT 4,
		status TEXT NOT NULL DEFAULT 'ALLOCATED',
		released_at TIMESTAMPTZ
	);
	CREATE TABLE IF NOT EXISTS sites (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		network_id UUID NOT NULL REFERENCES networks(id),
		name TEXT NOT NULL,
		local_cidrs TEXT[] DEFAULT '{}'
	);
	`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("failed to create test schema: %v", err)
	}
}

func cleanupTestData(t *testing.T, db *sql.DB) {
	t.Helper()
	db.Exec("DELETE FROM ip_allocations")
	db.Exec("DELETE FROM sites")
	db.Exec("DELETE FROM networks")
}

func insertTestNetwork(t *testing.T, db *sql.DB, tenantID, networkID, cidr string) {
	t.Helper()
	_, err := db.Exec(
		"INSERT INTO networks (id, tenant_id, name, tunnel_cidr_ipv4) VALUES ($1, $2, 'test', $3::inet)",
		networkID, tenantID, cidr)
	if err != nil {
		t.Fatalf("failed to insert test network: %v", err)
	}
}

func TestAllocateIPv4_Normal(t *testing.T) {
	db := getTestDB(t)
	setupTestSchema(t, db)
	defer cleanupTestData(t, db)

	tenantID := "00000000-0000-0000-0000-000000000001"
	networkID := "10000000-0000-0000-0000-000000000001"
	insertTestNetwork(t, db, tenantID, networkID, "10.0.0.0/24")

	ipam := New(db)
	ctx := context.Background()

	addr, err := ipam.AllocateIPv4(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("AllocateIPv4 failed: %v", err)
	}
	if addr != "10.0.0.1/32" {
		t.Errorf("expected 10.0.0.1/32, got %s", addr)
	}

	addr2, err := ipam.AllocateIPv4(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("second AllocateIPv4 failed: %v", err)
	}
	if addr2 != "10.0.0.2/32" {
		t.Errorf("expected 10.0.0.2/32, got %s", addr2)
	}
}

func TestAllocateIPv4_PoolExhaustion(t *testing.T) {
	db := getTestDB(t)
	setupTestSchema(t, db)
	defer cleanupTestData(t, db)

	tenantID := "00000000-0000-0000-0000-000000000002"
	networkID := "10000000-0000-0000-0000-000000000002"
	insertTestNetwork(t, db, tenantID, networkID, "10.1.0.0/30")

	ipam := New(db)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		_, err := ipam.AllocateIPv4(ctx, tenantID, networkID)
		if err != nil {
			t.Fatalf("allocation %d failed: %v", i+1, err)
		}
	}

	_, err := ipam.AllocateIPv4(ctx, tenantID, networkID)
	if err == nil {
		t.Error("expected pool exhaustion error, got nil")
	}
}

func TestAllocateIPv4_ReleasedAddressReused(t *testing.T) {
	db := getTestDB(t)
	setupTestSchema(t, db)
	defer cleanupTestData(t, db)

	tenantID := "00000000-0000-0000-0000-000000000003"
	networkID := "10000000-0000-0000-0000-000000000003"
	insertTestNetwork(t, db, tenantID, networkID, "10.2.0.0/30")

	ipam := New(db)
	ctx := context.Background()

	addr, err := ipam.AllocateIPv4(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("first allocation failed: %v", err)
	}

	err = ipam.ReleaseIPv4(ctx, networkID, addr)
	if err != nil {
		t.Fatalf("release failed: %v", err)
	}

	addr2, err := ipam.AllocateIPv4(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("reallocation failed: %v", err)
	}
	if addr2 != addr {
		t.Errorf("expected reused address %s, got %s", addr, addr2)
	}
}

func TestAllocateIPv4Fixed_Conflict(t *testing.T) {
	db := getTestDB(t)
	setupTestSchema(t, db)
	defer cleanupTestData(t, db)

	tenantID := "00000000-0000-0000-0000-000000000004"
	networkID := "10000000-0000-0000-0000-000000000004"
	insertTestNetwork(t, db, tenantID, networkID, "10.3.0.0/24")

	ipam := New(db)
	ctx := context.Background()

	err := ipam.AllocateIPv4Fixed(ctx, tenantID, networkID, "10.3.0.5/32")
	if err != nil {
		t.Fatalf("first fixed allocation failed: %v", err)
	}

	err = ipam.AllocateIPv4Fixed(ctx, tenantID, networkID, "10.3.0.5/32")
	if err == nil {
		t.Error("expected conflict error on duplicate fixed allocation, got nil")
	}
}

func TestReleaseIPv4_NotFound(t *testing.T) {
	db := getTestDB(t)
	setupTestSchema(t, db)
	defer cleanupTestData(t, db)

	tenantID := "00000000-0000-0000-0000-000000000005"
	networkID := "10000000-0000-0000-0000-000000000005"
	insertTestNetwork(t, db, tenantID, networkID, "10.4.0.0/24")

	ipam := New(db)
	ctx := context.Background()

	err := ipam.ReleaseIPv4(ctx, networkID, "10.4.0.99/32")
	if err == nil {
		t.Error("expected error releasing non-existent address, got nil")
	}
}

func TestGetPoolUtilization(t *testing.T) {
	db := getTestDB(t)
	setupTestSchema(t, db)
	defer cleanupTestData(t, db)

	tenantID := "00000000-0000-0000-0000-000000000006"
	networkID := "10000000-0000-0000-0000-000000000006"
	insertTestNetwork(t, db, tenantID, networkID, "10.5.0.0/30")

	ipam := New(db)
	ctx := context.Background()

	total, used, err := ipam.GetPoolUtilization(ctx, networkID)
	if err != nil {
		t.Fatalf("GetPoolUtilization failed: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total=2 for /30, got %d", total)
	}
	if used != 0 {
		t.Errorf("expected used=0, got %d", used)
	}

	_, err = ipam.AllocateIPv4(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("allocation failed: %v", err)
	}

	_, used, err = ipam.GetPoolUtilization(ctx, networkID)
	if err != nil {
		t.Fatalf("GetPoolUtilization after allocation failed: %v", err)
	}
	if used != 1 {
		t.Errorf("expected used=1, got %d", used)
	}
}

func TestCheckConflict_OverlappingCIDR(t *testing.T) {
	db := getTestDB(t)
	setupTestSchema(t, db)
	defer cleanupTestData(t, db)

	tenantID := "00000000-0000-0000-0000-000000000007"
	networkID := "10000000-0000-0000-0000-000000000007"
	insertTestNetwork(t, db, tenantID, networkID, "10.6.0.0/24")

	siteID := "20000000-0000-0000-0000-000000000001"
	_, err := db.Exec(
		"INSERT INTO sites (id, tenant_id, network_id, name, local_cidrs) VALUES ($1, $2, $3, 'site-a', $4)",
		siteID, tenantID, networkID, fmt.Sprintf("{%q}", "192.168.1.0/24"))
	if err != nil {
		t.Fatalf("failed to insert test site: %v", err)
	}

	ipam := New(db)
	ctx := context.Background()

	conflict, msg, err := ipam.CheckConflict(ctx, tenantID, networkID, "192.168.1.0/24")
	if err != nil {
		t.Fatalf("CheckConflict failed: %v", err)
	}
	if !conflict {
		t.Error("expected conflict for overlapping CIDR")
	}
	if msg == "" {
		t.Error("expected conflict message")
	}

	conflict, _, err = ipam.CheckConflict(ctx, tenantID, networkID, "172.16.0.0/24")
	if err != nil {
		t.Fatalf("CheckConflict for non-overlapping failed: %v", err)
	}
	if conflict {
		t.Error("expected no conflict for non-overlapping CIDR")
	}
}

func TestIPToInt_IntToIP(t *testing.T) {
	tests := []struct {
		ip   string
		want uint64
	}{
		{"0.0.0.0", 0},
		{"0.0.0.1", 1},
		{"10.0.0.1", 167772161},
		{"255.255.255.255", 4294967295},
	}
	for _, tt := range tests {
		parsed := net.ParseIP(tt.ip).To4()
		if parsed == nil {
			t.Fatalf("failed to parse %s as IPv4", tt.ip)
		}
		n := ipToInt(parsed)
		if n != tt.want {
			t.Errorf("ipToInt(%s) = %d, want %d", tt.ip, n, tt.want)
		}
		got := intToIP(n).String()
		if got != tt.ip {
			t.Errorf("intToIP(%d) = %s, want %s", n, got, tt.ip)
		}
	}
}

func TestCIDROverlap(t *testing.T) {
	_, n1, _ := net.ParseCIDR("10.0.0.0/24")
	_, n2, _ := net.ParseCIDR("10.0.1.0/24")
	_, n3, _ := net.ParseCIDR("10.0.0.128/25")
	_, n4, _ := net.ParseCIDR("192.168.0.0/24")

	if !cidrOverlap(n1, n3) {
		t.Error("expected 10.0.0.0/24 and 10.0.0.128/25 to overlap")
	}
	if cidrOverlap(n1, n2) {
		t.Error("expected 10.0.0.0/24 and 10.0.1.0/24 to not overlap")
	}
	if cidrOverlap(n1, n4) {
		t.Error("expected 10.0.0.0/24 and 192.168.0.0/24 to not overlap")
	}
}
