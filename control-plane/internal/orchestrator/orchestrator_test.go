package orchestrator

import (
	"context"
	"database/sql"
	"fmt"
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

func setupOrchestratorSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	schema := `
	CREATE TABLE IF NOT EXISTS tenants (
		id UUID PRIMARY KEY,
		name TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS networks (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL REFERENCES tenants(id),
		name TEXT NOT NULL,
		topology_type TEXT NOT NULL DEFAULT 'FULL_MESH',
		tunnel_cidr_ipv4 INET
	);
	CREATE TABLE IF NOT EXISTS sites (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		network_id UUID NOT NULL REFERENCES networks(id),
		name TEXT NOT NULL,
		local_cidrs TEXT[] DEFAULT '{}'
	);
	CREATE TABLE IF NOT EXISTS nodes (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		network_id UUID NOT NULL REFERENCES networks(id),
		site_id UUID REFERENCES sites(id),
		name TEXT NOT NULL,
		wireguard_public_key TEXT NOT NULL,
		endpoint TEXT DEFAULT '',
		listen_port INTEGER DEFAULT 51820,
		tunnel_ipv4 INET,
		tunnel_ipv6 INET,
		is_hub BOOLEAN DEFAULT false,
		is_relay BOOLEAN DEFAULT false,
		enabled BOOLEAN DEFAULT true,
		private_addresses TEXT[] DEFAULT '{}',
		updated_at TIMESTAMPTZ DEFAULT NOW()
	);
	CREATE TABLE IF NOT EXISTS peers (
		id UUID DEFAULT gen_random_uuid() PRIMARY KEY,
		tenant_id UUID NOT NULL,
		network_id UUID NOT NULL REFERENCES networks(id),
		source_node_id UUID NOT NULL REFERENCES nodes(id),
		target_node_id UUID NOT NULL REFERENCES nodes(id),
		source_public_key TEXT DEFAULT '',
		target_public_key TEXT DEFAULT '',
		allowed_ips TEXT[] DEFAULT '{}',
		endpoint TEXT DEFAULT '',
		persistent_keepalive INTEGER DEFAULT 25,
		connection_mode TEXT DEFAULT 'DIRECT',
		enabled BOOLEAN DEFAULT true,
		config_version BIGINT DEFAULT 1,
		updated_at TIMESTAMPTZ DEFAULT NOW(),
		UNIQUE(source_node_id, target_node_id)
	);
	`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("failed to create schema: %v", err)
	}
}

func cleanupOrchestratorData(t *testing.T, db *sql.DB) {
	t.Helper()
	db.Exec("DELETE FROM peers")
	db.Exec("DELETE FROM nodes")
	db.Exec("DELETE FROM sites")
	db.Exec("DELETE FROM networks")
	db.Exec("DELETE FROM tenants")
}

func insertTenant(t *testing.T, db *sql.DB, id string) {
	t.Helper()
	_, err := db.Exec("INSERT INTO tenants (id, name) VALUES ($1, 'test-tenant')", id)
	if err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
}

func insertNetwork(t *testing.T, db *sql.DB, tenantID, networkID, topology string) {
	t.Helper()
	_, err := db.Exec(
		"INSERT INTO networks (id, tenant_id, name, topology_type, tunnel_cidr_ipv4) VALUES ($1, $2, 'test-net', $3, '10.99.0.0/24'::inet)",
		networkID, tenantID, topology)
	if err != nil {
		t.Fatalf("insert network: %v", err)
	}
}

func insertNode(t *testing.T, db *sql.DB, id, tenantID, networkID, name, pubkey, tunnelIP string, isHub, enabled bool) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO nodes (id, tenant_id, network_id, name, wireguard_public_key, tunnel_ipv4, is_hub, enabled, endpoint, listen_port)
		 VALUES ($1, $2, $3, $4, $5, $6::inet, $7, $8, '1.2.3.4', 51820)`,
		id, tenantID, networkID, name, pubkey, tunnelIP, isHub, enabled)
	if err != nil {
		t.Fatalf("insert node %s: %v", name, err)
	}
}

func TestHubSpoke_PeerGeneration(t *testing.T) {
	db := getTestDB(t)
	setupOrchestratorSchema(t, db)
	defer cleanupOrchestratorData(t, db)

	tenantID := "a0000000-0000-0000-0000-000000000001"
	networkID := "b0000000-0000-0000-0000-000000000001"
	insertTenant(t, db, tenantID)
	insertNetwork(t, db, tenantID, networkID, "HUB_SPOKE")

	insertNode(t, db, "n1", tenantID, networkID, "hub", "pubkey-hub", "10.99.0.1", true, true)
	insertNode(t, db, "n2", tenantID, networkID, "spoke-1", "pubkey-s1", "10.99.0.2", false, true)
	insertNode(t, db, "n3", tenantID, networkID, "spoke-2", "pubkey-s2", "10.99.0.3", false, true)

	o := New(db, 100)
	ctx := context.Background()

	err := o.GeneratePeers(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("GeneratePeers failed: %v", err)
	}

	rows, err := db.QueryContext(ctx,
		`SELECT source_node_id, target_node_id FROM peers WHERE network_id = $1`,
		networkID)
	if err != nil {
		t.Fatalf("query peers: %v", err)
	}
	defer rows.Close()

	type pair struct{ src, dst string }
	var peers []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.src, &p.dst); err != nil {
			t.Fatalf("scan peer: %v", err)
		}
		peers = append(peers, p)
	}

	hasPeer := func(src, dst string) bool {
		for _, p := range peers {
			if p.src == src && p.dst == dst {
				return true
			}
		}
		return false
	}

	if !hasPeer("n2", "n1") || !hasPeer("n1", "n2") {
		t.Error("expected bidirectional peer between spoke-1 and hub")
	}
	if !hasPeer("n3", "n1") || !hasPeer("n1", "n3") {
		t.Error("expected bidirectional peer between spoke-2 and hub")
	}
	if hasPeer("n2", "n3") {
		t.Error("spoke-1 should NOT have spoke-2 as direct peer in hub-spoke")
	}
	if hasPeer("n3", "n2") {
		t.Error("spoke-2 should NOT have spoke-1 as direct peer in hub-spoke")
	}
}

func TestFullMesh_PeerGeneration(t *testing.T) {
	db := getTestDB(t)
	setupOrchestratorSchema(t, db)
	defer cleanupOrchestratorData(t, db)

	tenantID := "a0000000-0000-0000-0000-000000000002"
	networkID := "b0000000-0000-0000-0000-000000000002"
	insertTenant(t, db, tenantID)
	insertNetwork(t, db, tenantID, networkID, "FULL_MESH")

	insertNode(t, db, "n1", tenantID, networkID, "node-1", "pk1", "10.99.0.1", false, true)
	insertNode(t, db, "n2", tenantID, networkID, "node-2", "pk2", "10.99.0.2", false, true)
	insertNode(t, db, "n3", tenantID, networkID, "node-3", "pk3", "10.99.0.3", false, true)

	o := New(db, 100)
	ctx := context.Background()

	err := o.GeneratePeers(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("GeneratePeers failed: %v", err)
	}

	rows, err := db.QueryContext(ctx,
		`SELECT source_node_id, target_node_id FROM peers WHERE network_id = $1`,
		networkID)
	if err != nil {
		t.Fatalf("query peers: %v", err)
	}
	defer rows.Close()

	type pair struct{ src, dst string }
	peerMap := make(map[pair]bool)
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.src, &p.dst); err != nil {
			t.Fatalf("scan: %v", err)
		}
		peerMap[p] = true
	}

	expected := []pair{
		{"n1", "n2"}, {"n2", "n1"},
		{"n1", "n3"}, {"n3", "n1"},
		{"n2", "n3"}, {"n3", "n2"},
	}
	for _, p := range expected {
		if !peerMap[p] {
			t.Errorf("missing peer %s -> %s", p.src, p.dst)
		}
	}
	if len(peerMap) != 6 {
		t.Errorf("expected 6 peer entries, got %d", len(peerMap))
	}
}

func TestFullMesh_ExceedsMaxNodes(t *testing.T) {
	db := getTestDB(t)
	setupOrchestratorSchema(t, db)
	defer cleanupOrchestratorData(t, db)

	tenantID := "a0000000-0000-0000-0000-000000000003"
	networkID := "b0000000-0000-0000-0000-000000000003"
	insertTenant(t, db, tenantID)
	insertNetwork(t, db, tenantID, networkID, "FULL_MESH")

	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("n%d000000-0000-0000-0000-000000%06d", i, i)
		name := fmt.Sprintf("node-%d", i)
		pubkey := fmt.Sprintf("pubkey-%d", i)
		ip := fmt.Sprintf("10.99.0.%d", i+1)
		insertNode(t, db, id, tenantID, networkID, name, pubkey, ip, false, true)
	}

	o := New(db, 10)
	ctx := context.Background()

	err := o.GeneratePeers(ctx, tenantID, networkID)
	if err == nil {
		t.Error("expected error when full mesh exceeds max nodes")
	}
}

func TestHubDeletion(t *testing.T) {
	db := getTestDB(t)
	setupOrchestratorSchema(t, db)
	defer cleanupOrchestratorData(t, db)

	tenantID := "a0000000-0000-0000-0000-000000000004"
	networkID := "b0000000-0000-0000-0000-000000000004"
	insertTenant(t, db, tenantID)
	insertNetwork(t, db, tenantID, networkID, "HUB_SPOKE")

	insertNode(t, db, "hub1", tenantID, networkID, "hub-old", "pk-hub1", "10.99.0.1", true, true)
	insertNode(t, db, "hub2", tenantID, networkID, "hub-new", "pk-hub2", "10.99.0.2", true, true)
	insertNode(t, db, "sp1", tenantID, networkID, "spoke-1", "pk-sp1", "10.99.0.10", false, true)
	insertNode(t, db, "sp2", tenantID, networkID, "spoke-2", "pk-sp2", "10.99.0.11", false, true)

	o := New(db, 100)
	ctx := context.Background()

	err := o.GeneratePeers(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("initial GeneratePeers failed: %v", err)
	}

	_, err = db.ExecContext(ctx, "DELETE FROM nodes WHERE id = $1", "hub1")
	if err != nil {
		t.Fatalf("delete old hub: %v", err)
	}
	_, err = db.ExecContext(ctx, "DELETE FROM peers WHERE network_id = $1", networkID)
	if err != nil {
		t.Fatalf("clear peers: %v", err)
	}

	err = o.GeneratePeers(ctx, tenantID, networkID)
	if err != nil {
		t.Fatalf("re-generation after hub deletion failed: %v", err)
	}

	rows, err := db.QueryContext(ctx,
		`SELECT source_node_id, target_node_id FROM peers WHERE network_id = $1`,
		networkID)
	if err != nil {
		t.Fatalf("query peers: %v", err)
	}
	defer rows.Close()

	type pair struct{ src, dst string }
	var peers []pair
	for rows.Next() {
		var p pair
		rows.Scan(&p.src, &p.dst)
		peers = append(peers, p)
	}

	hasPeer := func(src, dst string) bool {
		for _, p := range peers {
			if p.src == src && p.dst == dst {
				return true
			}
		}
		return false
	}

	if !hasPeer("sp1", "hub2") || !hasPeer("hub2", "sp1") {
		t.Error("expected spokes to peer with remaining hub2")
	}
	for _, p := range peers {
		if p.src == "hub1" || p.dst == "hub1" {
			t.Error("deleted hub1 should not appear in peers")
		}
	}
}

func TestPgArray(t *testing.T) {
	if got := pgArray(nil); got != "{}" {
		t.Errorf("pgArray(nil) = %q, want {}", got)
	}
	if got := pgArray([]string{}); got != "{}" {
		t.Errorf("pgArray([]) = %q, want {}", got)
	}
	if got := pgArray([]string{"10.0.0.0/24"}); got != "{10.0.0.0/24}" {
		t.Errorf("pgArray single = %q, want {10.0.0.0/24}", got)
	}
	if got := pgArray([]string{"a", "b", "c"}); got != "{a,b,c}" {
		t.Errorf("pgArray multi = %q, want {a,b,c}", got)
	}
	escaped := pgArray([]string{`say "hello"`})
	if escaped != `{say \"hello\"}` {
		t.Errorf("pgArray escape = %q", escaped)
	}
}
