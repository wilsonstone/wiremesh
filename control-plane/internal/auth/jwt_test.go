package auth

import (
	"testing"
	"time"
)

func TestHashPassword_AndVerify(t *testing.T) {
	password := "SuperSecret123!"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if hash == "" {
		t.Fatal("hash is empty")
	}
	if !VerifyPassword(password, hash) {
		t.Error("VerifyPassword returned false for correct password")
	}
}

func TestVerifyPassword_Wrong(t *testing.T) {
	password := "CorrectHorseBattery"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if VerifyPassword("WrongPassword", hash) {
		t.Error("VerifyPassword returned true for wrong password")
	}
}

func TestJWTManager_AccessToken(t *testing.T) {
	m := NewJWTManager("test-secret-key-32bytes-long!", 15, 24)

	token, err := m.GenerateAccessToken("user-1", "tenant-1", "user@example.com", "ADMIN")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}
	if token == "" {
		t.Fatal("token is empty")
	}

	claims, err := m.ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}
	if claims.UserID != "user-1" {
		t.Errorf("expected UserID=user-1, got %s", claims.UserID)
	}
	if claims.TenantID != "tenant-1" {
		t.Errorf("expected TenantID=tenant-1, got %s", claims.TenantID)
	}
	if claims.Email != "user@example.com" {
		t.Errorf("expected Email=user@example.com, got %s", claims.Email)
	}
	if claims.Role != "ADMIN" {
		t.Errorf("expected Role=ADMIN, got %s", claims.Role)
	}
	if claims.Type != "access" {
		t.Errorf("expected Type=access, got %s", claims.Type)
	}
}

func TestJWTManager_RefreshToken(t *testing.T) {
	m := NewJWTManager("test-secret-key-32bytes-long!", 15, 24)

	token, err := m.GenerateRefreshToken("user-1", "tenant-1", "user@example.com", "ADMIN")
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	claims, err := m.ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}
	if claims.Type != "refresh" {
		t.Errorf("expected Type=refresh, got %s", claims.Type)
	}
}

func TestJWTManager_ExpiredToken(t *testing.T) {
	m := NewJWTManager("test-secret-key-32bytes-long!", 0, 24)

	token, err := m.GenerateAccessToken("user-1", "tenant-1", "user@example.com", "ADMIN")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	time.Sleep(time.Second)

	_, err = m.ValidateToken(token)
	if err != ErrExpiredToken {
		t.Errorf("expected ErrExpiredToken, got %v", err)
	}
}

func TestJWTManager_InvalidToken(t *testing.T) {
	m := NewJWTManager("test-secret-key-32bytes-long!", 15, 24)

	_, err := m.ValidateToken("invalid.token.string")
	if err != ErrInvalidToken {
		t.Errorf("expected ErrInvalidToken, got %v", err)
	}

	_, err = m.ValidateToken("")
	if err != ErrInvalidToken {
		t.Errorf("expected ErrInvalidToken for empty token, got %v", err)
	}

	other := NewJWTManager("different-secret-key-than-above!", 15, 24)
	validToken, _ := m.GenerateAccessToken("user-1", "tenant-1", "u@e.com", "R")
	_, err = other.ValidateToken(validToken)
	if err != ErrInvalidToken {
		t.Errorf("expected ErrInvalidToken for wrong secret, got %v", err)
	}
}
