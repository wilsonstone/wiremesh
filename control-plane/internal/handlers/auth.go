package handlers

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/wiremesh/control-plane/internal/auth"
)

// AuthHandler handles authentication endpoints
type AuthHandler struct {
	db     *sql.DB
	jwtMgr *auth.JWTManager
}

// NewAuthHandler creates a new auth handler
func NewAuthHandler(db *sql.DB, jwtMgr *auth.JWTManager) *AuthHandler {
	return &AuthHandler{db: db, jwtMgr: jwtMgr}
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type loginResponse struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	ExpiresIn    int      `json:"expires_in"`
	User         UserInfo `json:"user"`
}

type UserInfo struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	TenantID string `json:"tenant_id"`
}

// Login handles POST /api/v1/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	// Find user by email
	var (
		userID       string
		tenantID     string
		passwordHash string
		name         string
		role         string
		status       string
	)
	err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT id, tenant_id, password_hash, name, role, status FROM users WHERE email = $1 AND status = 'active'`,
		req.Email).Scan(&userID, &tenantID, &passwordHash, &name, &role, &status)
	if err != nil {
		if err == sql.ErrNoRows {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database error"})
		return
	}

	// Verify password
	if !auth.VerifyPassword(req.Password, passwordHash) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	// Generate tokens
	accessToken, err := h.jwtMgr.GenerateAccessToken(userID, tenantID, req.Email, role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}

	refreshToken, err := h.jwtMgr.GenerateRefreshToken(userID, tenantID, req.Email, role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}

	// Update last login
	_, _ = h.db.ExecContext(c.Request.Context(),
		`UPDATE users SET last_login_at = NOW() WHERE id = $1`, userID)

	c.JSON(http.StatusOK, loginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    30 * 60,
		User: UserInfo{
			ID:       userID,
			Email:    req.Email,
			Name:     name,
			Role:     role,
			TenantID: tenantID,
		},
	})
}

// Refresh handles POST /api/v1/auth/refresh
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	claims, err := h.jwtMgr.ValidateToken(req.RefreshToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired refresh token"})
		return
	}

	if claims.Type != "refresh" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token type"})
		return
	}

	accessToken, err := h.jwtMgr.GenerateAccessToken(claims.UserID, claims.TenantID, claims.Email, claims.Role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token": accessToken,
		"expires_in":   30 * 60,
	})
}

// Me handles GET /api/v1/auth/me
func (h *AuthHandler) Me(c *gin.Context) {
	userID := c.GetString("user_id")
	tenantID := c.GetString("tenant_id")

	var (
		email string
		name  string
		role  string
	)
	err := h.db.QueryRowContext(c.Request.Context(),
		`SELECT email, name, role FROM users WHERE id = $1 AND tenant_id = $2`,
		userID, tenantID).Scan(&email, &name, &role)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	c.JSON(http.StatusOK, UserInfo{
		ID:       userID,
		Email:    email,
		Name:     name,
		Role:     role,
		TenantID: tenantID,
	})
}

// Logout handles POST /api/v1/auth/logout
func (h *AuthHandler) Logout(c *gin.Context) {
	// Stateless JWT - client discards tokens
	// In production, add token to Redis blacklist
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}
