package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/minha/ec2-idp/internal/api"
	"github.com/minha/ec2-idp/internal/api/middleware"
	"github.com/minha/ec2-idp/internal/config"
	"github.com/minha/ec2-idp/internal/db"
	"github.com/minha/ec2-idp/internal/repository"
	"github.com/minha/ec2-idp/internal/service"
	"github.com/minha/ec2-idp/internal/worker"
)

func main() {
	log.Println("Starting EC2 IDP Server...")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}
	log.Printf("Configuration loaded: server=%s, db=%s:%s/%s",
		cfg.Server.Addr(), cfg.Database.Host, cfg.Database.Port, cfg.Database.DBName)

	// Connect to database
	database, err := db.New(&cfg.Database)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer database.Close()
	log.Println("Connected to PostgreSQL database")

	// Verify database health
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := database.Health(ctx); err != nil {
		log.Fatalf("Database health check failed: %v", err)
	}
	log.Println("Database health check passed")

	// Initialize repositories
	userRepo := repository.NewUserRepository(database.Pool)
	instanceRepo := repository.NewInstanceRepository(database.Pool)

	// Initialize EC2 client
	// Use real AWS client if credentials are configured, otherwise use mock
	var ec2Client service.EC2Client
	if cfg.AWS.AccessKeyID != "" && cfg.AWS.SecretAccessKey != "" {
		awsClient, err := service.NewAWSEC2Client(&cfg.AWS)
		if err != nil {
			log.Fatalf("Failed to create AWS EC2 client: %v", err)
		}
		ec2Client = awsClient
		log.Printf("Using real AWS EC2 client (region: %s)", cfg.AWS.Region)
	} else {
		ec2Client = service.NewMockEC2Client()
		log.Println("Using mock EC2 client (set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY for real AWS)")
	}

	// Initialize rate limiter (uses Mutex for thread-safe access)
	rateLimiter := middleware.NewRateLimiter(cfg.RateLimit.Requests, cfg.RateLimit.Window)
	stopCleanup := rateLimiter.StartCleanup(5 * time.Minute)
	defer stopCleanup()
	log.Printf("Rate limiter initialized: %d requests per %v", cfg.RateLimit.Requests, cfg.RateLimit.Window)

	// Initialize job queue and worker pool (uses Channels + WaitGroup)
	workerCtx, workerCancel := context.WithCancel(context.Background())

	jobQueue := worker.NewJobQueue(cfg.Worker.QueueSize)
	processor := worker.NewProcessor(instanceRepo, userRepo, ec2Client)

	// Create and start worker pool
	// Multiple workers process jobs concurrently from the same queue
	workerPool := worker.NewPool(cfg.Worker.PoolSize, jobQueue, processor.Process)
	workerPool.Start(workerCtx)
	log.Printf("Worker pool initialized: %d workers, queue capacity=%d",
		cfg.Worker.PoolSize, cfg.Worker.QueueSize)

	// Initialize router
	router := api.NewRouter(userRepo, instanceRepo, rateLimiter, jobQueue)

	// Create HTTP server
	server := &http.Server{
		Addr:         cfg.Server.Addr(),
		Handler:      router.Handler(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("HTTP server listening on %s", cfg.Server.Addr())
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Wait for shutdown signal
	sig := <-sigChan
	log.Printf("Received signal %v, initiating shutdown...", sig)

	// Graceful shutdown with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	// 1. Shutdown HTTP server (stop accepting new requests)
	log.Println("Shutting down HTTP server...")
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	// 2. Cancel worker context and wait for workers to finish
	log.Println("Stopping worker pool...")
	workerCancel()
	workerPool.Shutdown(shutdownCtx)

	// 3. Close database connection
	log.Println("Closing database connection...")
	database.Close()

	log.Println("Shutdown complete")
}
