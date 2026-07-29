package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds all configuration for the control plane
type Config struct {
	Env          string
	AppName      string
	AppVersion   string

	// Database
	DBHost     string
	DBPort     string
	DBName     string
	DBUser     string
	DBPassword string
	DBSSLMode  string

	// Redis
	RedisHost     string
	RedisPort     string
	RedisPassword string
	RedisDB       int

	// API
	APIHost string
	APIPort string

	// JWT
	JWTSecret          string
	JWTAccessTTLMin    int
	JWTRefreshTTLHours int

	// Security
	ConfigSigningKey string
	EncryptionKey    string

	// Agent API
	AgentRateLimitPerMin int
	AgentTimeSkewSec     int

	// IPAM
	DefaultTunnelCIDR string
	DefaultMTU        int

	// Full Mesh
	FullMeshMaxNodes int

	// Logging
	LogLevel  string
	LogFormat string

	// SMTP
	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
}

// Load reads configuration from environment variables
func Load() *Config {
	return &Config{
		Env:                  getEnv("ENV", "development"),
		AppName:              getEnv("APP_NAME", "WireMesh"),
		AppVersion:           getEnv("APP_VERSION", "0.1.0"),
		DBHost:               getEnv("POSTGRES_HOST", "localhost"),
		DBPort:               getEnv("POSTGRES_PORT", "5432"),
		DBName:               getEnv("POSTGRES_DB", "wiremesh"),
		DBUser:               getEnv("POSTGRES_USER", "wiremesh"),
		DBPassword:           getEnv("POSTGRES_PASSWORD", "wiremesh"),
		DBSSLMode:           getEnv("POSTGRES_SSLMODE", "disable"),
		RedisHost:            getEnv("REDIS_HOST", "localhost"),
		RedisPort:            getEnv("REDIS_PORT", "6379"),
		RedisPassword:        getEnv("REDIS_PASSWORD", ""),
		RedisDB:              getEnvInt("REDIS_DB", 0),
		APIHost:              getEnv("CONTROL_API_HOST", "0.0.0.0"),
		APIPort:              getEnv("CONTROL_API_PORT", "8080"),
		JWTSecret:            getEnv("JWT_SECRET", "dev-secret-change-me"),
		JWTAccessTTLMin:      getEnvInt("JWT_ACCESS_TTL_MINUTES", 30),
		JWTRefreshTTLHours:   getEnvInt("JWT_REFRESH_TTL_HOURS", 168),
		ConfigSigningKey:     getEnv("CONFIG_SIGNING_KEY", "dev-signing-key-change-me"),
		EncryptionKey:        getEnv("ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef"),
		AgentRateLimitPerMin: getEnvInt("AGENT_API_RATE_LIMIT", 120),
		AgentTimeSkewSec:     getEnvInt("AGENT_TIME_SKEW_SECONDS", 300),
		DefaultTunnelCIDR:    getEnv("DEFAULT_TUNNEL_CIDR", "10.200.0.0/16"),
		DefaultMTU:           getEnvInt("DEFAULT_MTU", 1380),
		FullMeshMaxNodes:     getEnvInt("FULL_MESH_MAX_NODES", 20),
		LogLevel:             getEnv("LOG_LEVEL", "info"),
		LogFormat:            getEnv("LOG_FORMAT", "json"),
		SMTPHost:             getEnv("SMTP_HOST", ""),
		SMTPPort:             getEnv("SMTP_PORT", "587"),
		SMTPUser:             getEnv("SMTP_USER", ""),
		SMTPPassword:         getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:             getEnv("SMTP_FROM", "alerts@wiremesh.local"),
	}
}

// DSN returns the PostgreSQL connection string
func (c *Config) DSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.DBHost, c.DBPort, c.DBUser, c.DBPassword, c.DBName, c.DBSSLMode)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

// IsDev returns true if running in development mode
func (c *Config) IsDev() bool {
	return strings.ToLower(c.Env) == "development" || strings.ToLower(c.Env) == "dev"
}
