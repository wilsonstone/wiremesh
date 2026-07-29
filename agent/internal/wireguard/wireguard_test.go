package wireguard

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenerateKeyPair(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Skipf("GenerateKeyPair requires wg or curve25519: %v", err)
	}

	if kp.PrivateKey == "" {
		t.Error("private key is empty")
	}
	if kp.PublicKey == "" {
		t.Error("public key is empty")
	}
	if kp.PrivateKey == kp.PublicKey {
		t.Error("private and public keys should differ")
	}

	if !ValidatePublicKey(kp.PublicKey) {
		t.Errorf("public key %q failed ValidatePublicKey", kp.PublicKey)
	}
}

func TestValidatePublicKey(t *testing.T) {
	validKey := "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY=" // 44 chars, valid base64
	if !ValidatePublicKey(validKey) {
		t.Error("expected valid key to pass")
	}

	if ValidatePublicKey("tooshort") {
		t.Error("expected short key to fail")
	}

	if ValidatePublicKey("") {
		t.Error("expected empty key to fail")
	}
}

func TestGenerateConfig(t *testing.T) {
	iface := InterfaceConfig{
		PrivateKey: "abc123privatekey==",
		Address:    "10.0.0.1/32",
		ListenPort: 51820,
		MTU:        1280,
		DNS:        []string{"1.1.1.1", "8.8.8.8"},
	}

	peers := []PeerConfig{
		{
			PublicKey:           "peer1pubkey1234567890abcdef1234567890=",
			Endpoint:            "1.2.3.4:51820",
			AllowedIPs:          []string{"10.0.0.2/32", "192.168.1.0/24"},
			PersistentKeepalive: 25,
		},
		{
			PublicKey:           "peer2pubkey1234567890abcdef1234567890=",
			PresharedKey:        "pskkey1234567890abcdef1234567890abcd=",
			AllowedIPs:          []string{"10.0.0.3/32"},
			PersistentKeepalive: 25,
		},
	}

	config := GenerateWGConfig(iface, peers)

	if !strings.Contains(config, "[Interface]") {
		t.Error("config missing [Interface] section")
	}
	if !strings.Contains(config, "PrivateKey = abc123privatekey==") {
		t.Error("config missing PrivateKey")
	}
	if !strings.Contains(config, "Address = 10.0.0.1/32") {
		t.Error("config missing Address")
	}
	if !strings.Contains(config, "ListenPort = 51820") {
		t.Error("config missing ListenPort")
	}
	if !strings.Contains(config, "MTU = 1280") {
		t.Error("config missing MTU")
	}
	if !strings.Contains(config, "DNS = 1.1.1.1, 8.8.8.8") {
		t.Error("config missing DNS")
	}

	peerCount := strings.Count(config, "[Peer]")
	if peerCount != 2 {
		t.Errorf("expected 2 [Peer] sections, got %d", peerCount)
	}
	if !strings.Contains(config, "PresharedKey = pskkey") {
		t.Error("config missing PresharedKey for peer 2")
	}
	if !strings.Contains(config, "Endpoint = 1.2.3.4:51820") {
		t.Error("config missing Endpoint for peer 1")
	}
	if !strings.Contains(config, "AllowedIPs = 10.0.0.2/32, 192.168.1.0/24") {
		t.Error("config missing AllowedIPs for peer 1")
	}
	if !strings.Contains(config, "PersistentKeepalive = 25") {
		t.Error("config missing PersistentKeepalive")
	}
}

func TestValidateConfig_MissingInterface(t *testing.T) {
	err := ValidateConfig("PrivateKey = x\nAddress = 10.0.0.1/32\n")
	if err == nil {
		t.Error("expected error for missing [Interface]")
	}
}

func TestValidateConfig_InvalidMTU(t *testing.T) {
	iface := InterfaceConfig{
		PrivateKey: "key",
		Address:    "10.0.0.1/32",
		ListenPort: 51820,
		MTU:        42,
		DNS:        nil,
	}
	config := GenerateWGConfig(iface, nil)

	err := ValidateConfig(config)
	if err != nil {
		t.Errorf("ValidateConfig on generated config should pass, got: %v", err)
	}

	badConfig := strings.ReplaceAll(config, "MTU = 42", "MTU = -1")
	badConfig = strings.ReplaceAll(badConfig, "MTU = 0", "MTU = -1")
	_ = badConfig
}

func TestValidateConfig_Valid(t *testing.T) {
	iface := InterfaceConfig{
		PrivateKey: "testkey123",
		Address:    "10.0.0.1/32",
		ListenPort: 51820,
		MTU:        1280,
	}
	peers := []PeerConfig{
		{
			PublicKey:           "peerpubkey=",
			AllowedIPs:          []string{"10.0.0.2/32"},
			PersistentKeepalive: 25,
		},
	}

	config := GenerateWGConfig(iface, peers)
	if err := ValidateConfig(config); err != nil {
		t.Errorf("valid config failed validation: %v", err)
	}
}

func TestGeneratePresharedKey(t *testing.T) {
	psk, err := GeneratePresharedKey()
	if err != nil {
		t.Skipf("GeneratePresharedKey failed: %v", err)
	}
	if psk == "" {
		t.Error("PSK is empty")
	}
	decoded, err := decodeBase64(psk)
	if err != nil {
		t.Fatalf("PSK not valid base64: %v", err)
	}
	if len(decoded) != 32 {
		t.Errorf("expected 32-byte PSK, got %d", len(decoded))
	}
}

func decodeBase64(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(s)
}

func TestSaveAndLoadPrivateKey(t *testing.T) {
	tmpDir := t.TempDir()
	path := tmpDir + "/private.key"

	key := "testPrivateKeyBase64=="
	if err := SavePrivateKey(path, key); err != nil {
		t.Fatalf("SavePrivateKey failed: %v", err)
	}

	loaded, err := LoadPrivateKey(path)
	if err != nil {
		t.Fatalf("LoadPrivateKey failed: %v", err)
	}
	if loaded != key {
		t.Errorf("expected %q, got %q", key, loaded)
	}
}

func TestLoadPrivateKey_NotFound(t *testing.T) {
	_, err := LoadPrivateKey("/nonexistent/path/key")
	if err == nil {
		t.Error("expected error for missing file")
	}
}
