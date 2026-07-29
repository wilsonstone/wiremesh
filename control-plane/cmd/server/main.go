package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wiremesh/control-plane/internal/agentapi"
	"github.com/wiremesh/control-plane/internal/alerts"
	"github.com/wiremesh/control-plane/internal/auth"
	"github.com/wiremesh/control-plane/internal/config"
	"github.com/wiremesh/control-plane/internal/db"
	"github.com/wiremesh/control-plane/internal/handlers"
	"github.com/wiremesh/control-plane/internal/ipam"
	"github.com/wiremesh/control-plane/internal/middleware"
	"github.com/wiremesh/control-plane/internal/orchestrator"
	"github.com/wiremesh/control-plane/internal/scheduler"
)

func main() {
	mode := flag.String("mode", "serve", "Run mode: serve, worker, scheduler, seed, migrate")
	flag.Parse()

	cfg := config.Load()

	if cfg.IsDev() {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	// Connect to database
	database, err := db.Connect(cfg.DSN())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer database.Close()

	// Run migrations
	if err := db.Migrate(database); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}
	log.Println("Database migrations completed")

	// Initialize services
	jwtMgr := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTAccessTTLMin, cfg.JWTRefreshTTLHours)
	ipamSvc := ipam.New(database)
	orch := orchestrator.New(database, cfg.FullMeshMaxNodes)
	cfgGen := orchestrator.NewConfigGenerator(database, cfg.ConfigSigningKey)
	alertSvc := alerts.NewService(database, cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPFrom)

	switch *mode {
	case "migrate":
		log.Println("Migrations completed successfully")
		return

	case "seed":
		log.Println("Seeding not implemented in MVP - use migration auto-seed")
		return

	case "worker":
		runWorker(database, alertSvc, cfg)
		return

	case "scheduler":
		runScheduler(database, alertSvc, cfg)
		return

	case "serve":
		// Fall through to server
	}

	// Create Gin router
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(gin.Logger())
	r.Use(middleware.CORSMiddleware())

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"version": cfg.AppVersion,
			"time":    time.Now().UTC().Format(time.RFC3339),
		})
	})

	// API v1
	v1 := r.Group("/api/v1")

	// Auth handlers
	authHandler := handlers.NewAuthHandler(database, jwtMgr)
	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/login", authHandler.Login)
		authGroup.POST("/logout", authHandler.Logout)
		authGroup.POST("/refresh", authHandler.Refresh)
	}

	// Agent API (separate auth)
	agentHandler := agentapi.NewHandler(database, cfgGen, orch, cfg.ConfigSigningKey, cfg.AgentTimeSkewSec)
	agentGroup := v1.Group("/agent")
	agentGroup.Use(agentHandler.AgentAuthMiddleware())
	{
		// Enrollment doesn't require auth
		v1.POST("/agent/enroll", agentHandler.Enroll)
		// Other endpoints require agent auth
		agentGroup.POST("/heartbeat", agentHandler.Heartbeat)
		agentGroup.GET("/config", agentHandler.GetConfig)
		agentGroup.POST("/config-result", agentHandler.ConfigResult)
		agentGroup.POST("/metrics", agentHandler.Metrics)
		agentGroup.POST("/events", agentHandler.Events)
		agentGroup.POST("/rotate-key", agentHandler.RotateKey)
	}

	// Authenticated API routes
	authed := v1.Group("")
	authed.Use(middleware.AuthMiddleware(jwtMgr))
	{
		// Auth - authenticated
		authed.GET("/auth/me", authHandler.Me)

		// Dashboard
		dashHandler := handlers.NewDashboardHandler(database)
		authed.GET("/dashboard/stats", dashHandler.Stats)

		// Networks
		netHandler := handlers.NewNetworkHandler(database, ipamSvc, orch)
		authed.GET("/networks", netHandler.List)
		authed.POST("/networks", netHandler.Create)
		authed.GET("/networks/:id", netHandler.Get)
		authed.PATCH("/networks/:id", netHandler.Patch)
		authed.DELETE("/networks/:id", netHandler.Delete)
		authed.GET("/networks/:id/topology", netHandler.Topology)

		// Sites
		siteHandler := handlers.NewSiteHandler(database)
		authed.GET("/sites", siteHandler.List)
		authed.POST("/sites", siteHandler.Create)
		authed.GET("/sites/:id", siteHandler.Get)
		authed.DELETE("/sites/:id", siteHandler.Delete)

		// Nodes
		nodeHandler := handlers.NewNodeHandler(database, ipamSvc, orch, cfgGen)
		authed.GET("/nodes", nodeHandler.List)
		authed.POST("/nodes", nodeHandler.Create)
		authed.GET("/nodes/:id", nodeHandler.Get)
		authed.DELETE("/nodes/:id", nodeHandler.Delete)
		authed.POST("/nodes/:id/disable", nodeHandler.Disable)
		authed.POST("/nodes/:id/rotate-token", nodeHandler.RotateToken)
		authed.POST("/nodes/:id/generate-enrollment", nodeHandler.GenerateEnrollment)
		authed.GET("/nodes/:id/metrics", nodeHandler.GetMetrics)
		authed.GET("/nodes/:id/config", nodeHandler.GetConfig)

		// Routes
		routeHandler := handlers.NewRouteHandler(database)
		authed.GET("/routes", routeHandler.List)
		authed.POST("/routes", routeHandler.Create)
		authed.DELETE("/routes/:id", routeHandler.Delete)

		// ACL
		aclHandler := handlers.NewACLHandler(database)
		authed.GET("/acl-policies", aclHandler.List)
		authed.POST("/acl-policies", aclHandler.Create)
		authed.DELETE("/acl-policies/:id", aclHandler.Delete)
		authed.POST("/acl-policies/validate", aclHandler.Validate)

		// Alerts
		alertHandler := handlers.NewAlertHandler(database)
		authed.GET("/alerts", alertHandler.List)
		authed.POST("/alerts/:id/acknowledge", alertHandler.Acknowledge)

		// Audit logs
		auditHandler := handlers.NewAuditHandler(database)
		authed.GET("/audit-logs", auditHandler.List)
	}

	// Start server
	srv := &http.Server{
		Addr:         fmt.Sprintf("%s:%s", cfg.APIHost, cfg.APIPort),
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("WireMesh Control Plane starting on %s:%s (env: %s)", cfg.APIHost, cfg.APIPort, cfg.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited")
}

func runWorker(database interface{}, alertSvc *alerts.Service, cfg *config.Config) {
	log.Println("Worker started")
	// Worker processes background jobs

	// In MVP, worker is mostly idle - jobs are triggered inline
	// Future: process config generation, alert notifications, etc.

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		// Check for node timeouts
		_ = alertSvc.CheckNodeTimeouts(ctx)
		cancel()
	}
}

func runScheduler(database interface{}, alertSvc *alerts.Service, cfg *config.Config) {
	log.Println("Scheduler started")

	sched := scheduler.New(alertSvc, cfg)
	sched.Start()

	// Block forever
	select {}
}
