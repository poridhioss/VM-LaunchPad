package api

import (
	"log"
	"net/http"
	"time"

	"github.com/minha/ec2-idp/internal/api/handlers"
	"github.com/minha/ec2-idp/internal/api/middleware"
	"github.com/minha/ec2-idp/internal/repository"
	"github.com/minha/ec2-idp/internal/worker"
)

type Router struct {
	mux          *http.ServeMux
	userRepo     repository.UserRepository
	instanceRepo repository.InstanceRepository
	rateLimiter  *middleware.RateLimiter
	jobQueue     *worker.JobQueue
}

func NewRouter(
	userRepo repository.UserRepository,
	instanceRepo repository.InstanceRepository,
	rateLimiter *middleware.RateLimiter,
	jobQueue *worker.JobQueue,
) *Router {
	r := &Router{
		mux:          http.NewServeMux(),
		userRepo:     userRepo,
		instanceRepo: instanceRepo,
		rateLimiter:  rateLimiter,
		jobQueue:     jobQueue,
	}
	r.setupRoutes()
	return r
}

func (r *Router) setupRoutes() {
	// Handlers
	healthHandler := handlers.NewHealthHandler()
	instanceHandler := handlers.NewInstanceHandler(r.instanceRepo)
	jobHandler := handlers.NewJobHandler(r.jobQueue)

	// Middleware chain: auth -> rateLimit -> handler
	auth := middleware.Auth(r.userRepo)
	rateLimit := r.rateLimiter.Middleware

	protected := func(h http.Handler) http.Handler {
		return auth(rateLimit(h))
	}

	// Public routes
	r.mux.HandleFunc("GET /health", healthHandler.Health)

	// Instance routes
	// GET operations are sync (fast reads from DB)
	r.mux.Handle("GET /api/v1/instances", protected(http.HandlerFunc(instanceHandler.List)))
	r.mux.Handle("GET /api/v1/instances/{id}", protected(http.HandlerFunc(instanceHandler.Get)))

	// Mutation operations are async (return job ID immediately)
	r.mux.Handle("POST /api/v1/instances", protected(http.HandlerFunc(jobHandler.Launch)))
	r.mux.Handle("PUT /api/v1/instances/{id}/start", protected(http.HandlerFunc(jobHandler.Start)))
	r.mux.Handle("PUT /api/v1/instances/{id}/stop", protected(http.HandlerFunc(jobHandler.Stop)))
	r.mux.Handle("DELETE /api/v1/instances/{id}", protected(http.HandlerFunc(jobHandler.Terminate)))

	// Job status endpoint
	r.mux.Handle("GET /api/v1/jobs/{id}", protected(http.HandlerFunc(jobHandler.GetJob)))
}

func (r *Router) Handler() http.Handler {
	return loggingMiddleware(r.mux)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(wrapped, r)
		log.Printf("%s %s %d %v", r.Method, r.URL.Path, wrapped.statusCode, time.Since(start))
	})
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}
