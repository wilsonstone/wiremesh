package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/wiremesh/control-plane/internal/alerts"
	"github.com/wiremesh/control-plane/internal/config"
)

// Scheduler runs periodic tasks
type Scheduler struct {
	alertSvc *alerts.Service
	cfg      *config.Config
	stopCh   chan struct{}
}

// New creates a new scheduler
func New(alertSvc *alerts.Service, cfg *config.Config) *Scheduler {
	return &Scheduler{
		alertSvc: alertSvc,
		cfg:      cfg,
		stopCh:   make(chan struct{}),
	}
}

// Start begins the scheduler loop
func (s *Scheduler) Start() {
	// Node heartbeat timeout check - every 30 seconds
	go s.runPeriodic("heartbeat-check", 30*time.Second, func(ctx context.Context) {
		if err := s.alertSvc.CheckNodeTimeouts(ctx); err != nil {
			log.Printf("Heartbeat check error: %v", err)
		}
	})

	// Clean up old nonces - every 5 minutes
	go s.runPeriodic("nonce-cleanup", 5*time.Minute, func(ctx context.Context) {
		// Clean up nonces older than time skew
		// This is handled by the database in production
	})

	// Clean up old metrics - every hour
	go s.runPeriodic("metrics-cleanup", time.Hour, func(ctx context.Context) {
		// Retain 30 days of metrics
		// This is handled by a retention policy in production
	})

	log.Println("Scheduler started with periodic tasks")
}

// Stop stops the scheduler
func (s *Scheduler) Stop() {
	close(s.stopCh)
}

func (s *Scheduler) runPeriodic(name string, interval time.Duration, fn func(ctx context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			fn(ctx)
			cancel()
		case <-s.stopCh:
			log.Printf("Scheduler task %s stopped", name)
			return
		}
	}
}
