package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/minha/ec2-idp/internal/api/middleware"
	"github.com/minha/ec2-idp/internal/api/response"
	"github.com/minha/ec2-idp/internal/models"
	"github.com/minha/ec2-idp/internal/worker"
)

// JobHandler handles async job operations
type JobHandler struct {
	queue *worker.JobQueue
}

func NewJobHandler(queue *worker.JobQueue) *JobHandler {
	return &JobHandler{queue: queue}
}

// LaunchRequest represents an instance launch request
type LaunchRequest struct {
	Name         string `json:"name"`
	InstanceType string `json:"instance_type"`
}

// JobResponse represents the response for async operations
type JobResponse struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

// Launch handles POST /api/v1/instances
// Returns immediately with a job ID
func (h *JobHandler) Launch(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		response.Unauthorized(w)
		return
	}

	var req LaunchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.BadRequest(w, "Invalid JSON body")
		return
	}

	if req.Name == "" {
		response.BadRequest(w, "name is required")
		return
	}
	if req.InstanceType == "" {
		response.BadRequest(w, "instance_type is required")
		return
	}
	if !models.IsValidInstanceType(req.InstanceType) {
		response.BadRequest(w, "Invalid instance type. Allowed: t2.micro, t2.small, t2.medium, t3.small, t3.medium")
		return
	}

	job, err := worker.CreateLaunchJob(user.ID, req.Name, req.InstanceType)
	if err != nil {
		response.InternalError(w)
		return
	}

	if !h.queue.TrySubmit(job) {
		response.Error(w, http.StatusServiceUnavailable, "Job queue is full, try again later", "QUEUE_FULL")
		return
	}

	response.JSON(w, http.StatusAccepted, JobResponse{
		JobID:  job.ID.String(),
		Status: string(job.Status),
	})
}

// Start handles PUT /api/v1/instances/{id}/start
func (h *JobHandler) Start(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		response.Unauthorized(w)
		return
	}

	instanceID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		response.BadRequest(w, "Invalid instance ID")
		return
	}

	job, err := worker.CreateStartJob(user.ID, instanceID)
	if err != nil {
		response.InternalError(w)
		return
	}

	if !h.queue.TrySubmit(job) {
		response.Error(w, http.StatusServiceUnavailable, "Job queue is full", "QUEUE_FULL")
		return
	}

	response.JSON(w, http.StatusAccepted, JobResponse{
		JobID:  job.ID.String(),
		Status: string(job.Status),
	})
}

// Stop handles PUT /api/v1/instances/{id}/stop
func (h *JobHandler) Stop(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		response.Unauthorized(w)
		return
	}

	instanceID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		response.BadRequest(w, "Invalid instance ID")
		return
	}

	job, err := worker.CreateStopJob(user.ID, instanceID)
	if err != nil {
		response.InternalError(w)
		return
	}

	if !h.queue.TrySubmit(job) {
		response.Error(w, http.StatusServiceUnavailable, "Job queue is full", "QUEUE_FULL")
		return
	}

	response.JSON(w, http.StatusAccepted, JobResponse{
		JobID:  job.ID.String(),
		Status: string(job.Status),
	})
}

// Terminate handles DELETE /api/v1/instances/{id}
func (h *JobHandler) Terminate(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		response.Unauthorized(w)
		return
	}

	instanceID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		response.BadRequest(w, "Invalid instance ID")
		return
	}

	job, err := worker.CreateTerminateJob(user.ID, instanceID)
	if err != nil {
		response.InternalError(w)
		return
	}

	if !h.queue.TrySubmit(job) {
		response.Error(w, http.StatusServiceUnavailable, "Job queue is full", "QUEUE_FULL")
		return
	}

	response.JSON(w, http.StatusAccepted, JobResponse{
		JobID:  job.ID.String(),
		Status: string(job.Status),
	})
}

// GetJob handles GET /api/v1/jobs/{id}
func (h *JobHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		response.Unauthorized(w)
		return
	}

	jobID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		response.BadRequest(w, "Invalid job ID")
		return
	}

	job, ok := h.queue.GetJob(jobID)
	if !ok {
		response.NotFound(w, "Job not found")
		return
	}

	if job.UserID != user.ID {
		response.NotFound(w, "Job not found")
		return
	}

	response.Success(w, job)
}
