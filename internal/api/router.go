package api

import (
	"log"
	"net/http"
	"time"

	"github.com/minha/ec2-idp/internal/api/handlers"
	"github.com/minha/ec2-idp/internal/repository"
	"github.com/minha/ec2-idp/internal/worker"
)

type Router struct {
	mux          *http.ServeMux
	instanceRepo repository.InstanceRepository
	jobQueue     *worker.JobQueue
}

func NewRouter(
	instanceRepo repository.InstanceRepository,
	jobQueue *worker.JobQueue,
) *Router {
	r := &Router{
		mux:          http.NewServeMux(),
		instanceRepo: instanceRepo,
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

	// Public routes - no authentication required
	r.mux.HandleFunc("GET /health", healthHandler.Health)

	// Instance routes
	// GET operations are sync (fast reads from DB)
	r.mux.HandleFunc("GET /api/v1/instances", instanceHandler.List)
	r.mux.HandleFunc("GET /api/v1/instances/{id}", instanceHandler.Get)

	// Mutation operations are async (return job ID immediately)
	r.mux.HandleFunc("POST /api/v1/instances", jobHandler.Launch)
	r.mux.HandleFunc("PUT /api/v1/instances/{id}/start", jobHandler.Start)
	r.mux.HandleFunc("PUT /api/v1/instances/{id}/stop", jobHandler.Stop)
	r.mux.HandleFunc("DELETE /api/v1/instances/{id}", jobHandler.Terminate)

	// Job status endpoint
	r.mux.HandleFunc("GET /api/v1/jobs/{id}", jobHandler.GetJob)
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
