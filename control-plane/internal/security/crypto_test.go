package security

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"
)

func TestHashAndVerifyToken(t *testing.T) {
	token := "my-secret-enrollment-token"
	hash := HashToken(token)
	if hash == "" {
		t.Fatal("hash is empty")
	}
	if hash == token {
		t.Error("hash should not equal original token")
	}
	if len(hash) != 64 {
		t.Errorf("expected 64-char hex hash, got %d chars", len(hash))
	}

	sameHash := HashToken(token)
	if sameHash != hash {
		t.Error("same input should produce same hash")
	}

	diffHash := HashToken("different-token")
	if diffHash == hash {
		t.Error("different inputs should produce different hashes")
	}
}

func TestEncryptDecrypt_Roundtrip(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	keyHex := hex.EncodeToString(key)

	plaintext := "Hello, WireMesh! This is a secret message."
	ciphertext, err := Encrypt(plaintext, keyHex)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if ciphertext == "" {
		t.Fatal("ciphertext is empty")
	}
	if ciphertext == plaintext {
		t.Error("ciphertext should not equal plaintext")
	}

	decrypted, err := Decrypt(ciphertext, keyHex)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if decrypted != plaintext {
		t.Errorf("expected %q, got %q", plaintext, decrypted)
	}

	ciphertext2, _ := Encrypt(plaintext, keyHex)
	if ciphertext2 == ciphertext {
		t.Error("two encryptions of same plaintext should differ (random nonce)")
	}
}

func TestEncryptDecrypt_WrongKey(t *testing.T) {
	key1 := hex.EncodeToString(make32byteKey())
	key2 := hex.EncodeToString(make32byteKeyAlt())

	ciphertext, err := Encrypt("test data", key1)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	_, err = Decrypt(ciphertext, key2)
	if err == nil {
		t.Error("expected error decrypting with wrong key")
	}
}

func TestEncrypt_InvalidKey(t *testing.T) {
	_, err := Encrypt("test", "not-hex")
	if err == nil {
		t.Error("expected error for invalid hex key")
	}

	_, err = Encrypt("test", hex.EncodeToString([]byte("short")))
	if err == nil {
		t.Error("expected error for key shorter than 32 bytes")
	}
}

func TestSignAndVerify(t *testing.T) {
	key := "signing-key-123"
	payload := `{"interface":{"address":"10.0.0.1/32"},"peers":[]}`

	sig := SignConfig(payload, key)
	if sig == "" {
		t.Fatal("signature is empty")
	}
	if len(sig) != 64 {
		t.Errorf("expected 64-char hex signature, got %d chars", len(sig))
	}

	if !VerifyConfigSignature(payload, sig, key) {
		t.Error("VerifyConfigSignature returned false for valid signature")
	}
}

func TestSignAndVerify_InvalidSignature(t *testing.T) {
	key := "signing-key-123"
	payload := `{"interface":{"address":"10.0.0.1/32"}}`

	if VerifyConfigSignature(payload, "badsignature", key) {
		t.Error("expected false for invalid signature")
	}

	sig := SignConfig(payload, key)
	tampered := strings.ReplaceAll(payload, "10.0.0.1", "10.0.0.2")
	if VerifyConfigSignature(tampered, sig, key) {
		t.Error("expected false for tampered payload")
	}

	if VerifyConfigSignature(payload, sig, "wrong-key") {
		t.Error("expected false for wrong key")
	}
}

func TestGenerateToken(t *testing.T) {
	token, err := GenerateRandomToken(32)
	if err != nil {
		t.Fatalf("GenerateRandomToken failed: %v", err)
	}
	if token == "" {
		t.Fatal("token is empty")
	}
	decoded, err := hex.DecodeString(token)
	if err != nil {
		t.Fatalf("token is not valid hex: %v", err)
	}
	if len(decoded) != 32 {
		t.Errorf("expected 32 bytes, got %d", len(decoded))
	}

	token2, _ := GenerateRandomToken(32)
	if token2 == token {
		t.Error("two generated tokens should differ")
	}
}

func TestGenerateEnrollmentToken(t *testing.T) {
	token, err := GenerateEnrollmentToken()
	if err != nil {
		t.Fatalf("GenerateEnrollmentToken failed: %v", err)
	}
	decoded, _ := hex.DecodeString(token)
	if len(decoded) != 32 {
		t.Errorf("expected 32 bytes for enrollment token, got %d", len(decoded))
	}
}

func TestGenerateNodeToken(t *testing.T) {
	token, err := GenerateNodeToken()
	if err != nil {
		t.Fatalf("GenerateNodeToken failed: %v", err)
	}
	decoded, _ := hex.DecodeString(token)
	if len(decoded) != 48 {
		t.Errorf("expected 48 bytes for node token, got %d", len(decoded))
	}
}

func TestGenerateNonce(t *testing.T) {
	nonce, err := GenerateNonce()
	if err != nil {
		t.Fatalf("GenerateNonce failed: %v", err)
	}
	decoded, _ := hex.DecodeString(nonce)
	if len(decoded) != 16 {
		t.Errorf("expected 16 bytes for nonce, got %d", len(decoded))
	}
}

func make32byteKey() []byte {
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func make32byteKeyAlt() []byte {
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i + 100)
	}
	return b
}
