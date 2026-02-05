package worker

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// JobType represents the type of EC2 operation
type JobType string

const (
	JobTypeLaunch    JobType = "launch"
	JobTypeStart     JobType = "start"
	JobTypeStop      JobType = "stop"
	JobTypeTerminate JobType = "terminate"
)

// JobStatus represents the current state of a job
type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusProcessing JobStatus = "processing"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
)

// Job represents an async EC2 operation to be processed
type Job struct {
	ID         uuid.UUID       `json:"id"`
	UserID     uuid.UUID       `json:"user_id"`
	Type       JobType         `json:"type"`
	Status     JobStatus       `json:"status"`
	Payload    json.RawMessage `json:"payload"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
	InstanceID *uuid.UUID      `json:"instance_id,omitempty"` // For start/stop/terminate
}

// LaunchPayload contains data for launching a new instance
type LaunchPayload struct {
	Name         string `json:"name"`
	InstanceType string `json:"instance_type"`
}

// InstancePayload contains data for start/stop/terminate operations
type InstancePayload struct {
	InstanceID uuid.UUID `json:"instance_id"`
}

// LaunchResult contains the result of a launch operation
type LaunchResult struct {
	InstanceID    uuid.UUID `json:"instance_id"`
	AWSInstanceID string    `json:"aws_instance_id"`
	Status        string    `json:"status"`
}

// NewJob creates a new job with the given parameters
func NewJob(userID uuid.UUID, jobType JobType, payload interface{}) (*Job, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	return &Job{
		ID:        uuid.New(),
		UserID:    userID,
		Type:      jobType,
		Status:    JobStatusPending,
		Payload:   payloadBytes,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// SetResult sets the job result and marks it as completed
func (j *Job) SetResult(result interface{}) error {
	resultBytes, err := json.Marshal(result)
	if err != nil {
		return err
	}
	j.Result = resultBytes
	j.Status = JobStatusCompleted
	j.UpdatedAt = time.Now()
	return nil
}

// SetError marks the job as failed with an error message
func (j *Job) SetError(errMsg string) {
	j.Error = errMsg
	j.Status = JobStatusFailed
	j.UpdatedAt = time.Now()
}

// SetProcessing marks the job as currently being processed
func (j *Job) SetProcessing() {
	j.Status = JobStatusProcessing
	j.UpdatedAt = time.Now()
}

// ParseLaunchPayload extracts launch payload from job
func (j *Job) ParseLaunchPayload() (*LaunchPayload, error) {
	var payload LaunchPayload
	if err := json.Unmarshal(j.Payload, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

// ParseInstancePayload extracts instance payload from job
func (j *Job) ParseInstancePayload() (*InstancePayload, error) {
	var payload InstancePayload
	if err := json.Unmarshal(j.Payload, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}
