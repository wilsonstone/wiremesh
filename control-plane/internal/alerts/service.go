package alerts

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Service handles alert management and notifications
type Service struct {
	db        *sql.DB
	smtpHost  string
	smtpPort  string
	smtpUser  string
	smtpPass  string
	smtpFrom  string
}

// NewService creates a new alert service
func NewService(db *sql.DB, smtpHost, smtpPort, smtpUser, smtpPass, smtpFrom string) *Service {
	return &Service{
		db:       db,
		smtpHost: smtpHost,
		smtpPort: smtpPort,
		smtpUser: smtpUser,
		smtpPass: smtpPass,
		smtpFrom: smtpFrom,
	}
}

// AlertInput represents input for creating an alert
type AlertInput struct {
	TenantID   string
	NodeID     string
	NetworkID  string
	Type       string
	Severity   string
	Title      string
	Message    string
}

// Create creates a new alert and sends notifications
func (s *Service) Create(ctx context.Context, input AlertInput) error {
	fingerprint := fmt.Sprintf("%s:%s:%s", input.Type, input.NodeID, input.NetworkID)

	// Check for existing firing alert with same fingerprint
	var existingID string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM alerts WHERE tenant_id = $1 AND fingerprint = $2 AND status = 'firing'`,
		input.TenantID, fingerprint).Scan(&existingID)

	if err == nil {
		// Alert already firing, update message
		_, _ = s.db.ExecContext(ctx,
			`UPDATE alerts SET message = $3, updated_at = NOW() WHERE id = $1 AND tenant_id = $2`,
			existingID, input.TenantID, input.Message)
		return nil
	}

	// Create new alert
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO alerts (tenant_id, node_id, network_id, type, severity, title, message, status, fingerprint)
		VALUES ($1, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid, $4, $5, $6, $7, 'firing', $8)
	`, input.TenantID, input.NodeID, input.NetworkID,
		input.Type, input.Severity, input.Title, input.Message, fingerprint)
	if err != nil {
		return fmt.Errorf("failed to create alert: %w", err)
	}

	// Send notifications
	go s.sendNotifications(input.TenantID, input)

	return nil
}

// Resolve resolves alerts matching the fingerprint
func (s *Service) Resolve(ctx context.Context, tenantID, alertType, nodeID string) error {
	fingerprint := fmt.Sprintf("%s:%s:", alertType, nodeID)

	_, err := s.db.ExecContext(ctx, `
		UPDATE alerts SET status = 'resolved', resolved_at = NOW()
		WHERE tenant_id = $1 AND fingerprint LIKE $2 || '%' AND status = 'firing'
	`, tenantID, fingerprint)
	return err
}

// CheckNodeTimeouts checks for nodes that haven't sent heartbeat in a while
func (s *Service) CheckNodeTimeouts(ctx context.Context) error {
	// Find nodes that are ONLINE but haven't heartbeat in 90 seconds
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, name, last_heartbeat_at
		FROM nodes
		WHERE status = 'ONLINE'
		AND last_heartbeat_at < NOW() - INTERVAL '90 seconds'
		AND enabled = true
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var nodeID, tenantID, name string
		var lastHeartbeat sql.NullTime
		rows.Scan(&nodeID, &tenantID, &name, &lastHeartbeat)

		// Mark node as offline
		_, _ = s.db.ExecContext(ctx,
			`UPDATE nodes SET status = 'OFFLINE' WHERE id = $1`, nodeID)

		// Create alert
		_ = s.Create(ctx, AlertInput{
			TenantID: tenantID,
			NodeID:   nodeID,
			Type:     "node_offline",
			Severity: "critical",
			Title:    fmt.Sprintf("Node %s is offline", name),
			Message:  fmt.Sprintf("Node %s has not sent heartbeat since %s", name, lastHeartbeat.Time.Format(time.RFC3339)),
		})
	}

	return nil
}

// sendNotifications sends alert notifications through configured channels
func (s *Service) sendNotifications(tenantID string, alert AlertInput) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Get notification channels
	rows, err := s.db.QueryContext(ctx,
		`SELECT type, config FROM notification_channels WHERE tenant_id = $1 AND enabled = true`,
		tenantID)
	if err != nil {
		return
	}
	defer rows.Close()

	for rows.Next() {
		var chanType, configStr string
		rows.Scan(&chanType, &configStr)

		var config map[string]interface{}
		if err := json.Unmarshal([]byte(configStr), &config); err != nil {
			continue
		}

		switch chanType {
		case "webhook":
			s.sendWebhook(config, alert)
		case "email":
			s.sendEmail(config, alert)
		case "wechat":
			s.sendWebhook(config, alert) // WeChat robot uses similar webhook
		case "dingtalk":
			s.sendWebhook(config, alert)
		case "feishu":
			s.sendWebhook(config, alert)
		case "telegram":
			s.sendTelegram(config, alert)
		}
	}
}

func (s *Service) sendWebhook(config map[string]interface{}, alert AlertInput) {
	url, ok := config["url"].(string)
	if !ok || url == "" {
		return
	}

	payload := map[string]interface{}{
		"type":      alert.Type,
		"severity":  alert.Severity,
		"title":     alert.Title,
		"message":   alert.Message,
		"node_id":   alert.NodeID,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}

	body, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return
	}
	defer resp.Body.Close()
}

func (s *Service) sendEmail(config map[string]interface{}, alert AlertInput) {
	if s.smtpHost == "" {
		return
	}
	to, ok := config["to"].(string)
	if !ok || to == "" {
		return
	}

	// For MVP, log the email instead of sending
	// In production, use net/smtp to send
	_ = to
	_ = alert
}

func (s *Service) sendTelegram(config map[string]interface{}, alert AlertInput) {
	botToken, ok := config["bot_token"].(string)
	if !ok || botToken == "" {
		return
	}
	chatID, ok := config["chat_id"].(string)
	if !ok || chatID == "" {
		return
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", botToken)
	payload := map[string]interface{}{
		"chat_id": chatID,
		"text":    fmt.Sprintf("[%s] %s\n%s", strings.ToUpper(alert.Severity), alert.Title, alert.Message),
	}

	body, _ := json.Marshal(payload)
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return
	}
	defer resp.Body.Close()
}
