package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusProcessing JobStatus = "processing"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
)

type JobType string

const (
	JobTypeLaunch    JobType = "launch"
	JobTypeStart     JobType = "start"
	JobTypeStop      JobType = "stop"
	JobTypeTerminate JobType = "terminate"
)

type Job struct {
	ID        uuid.UUID       `json:"id" db:"id"`
	UserID    uuid.UUID       `json:"user_id" db:"user_id"`
	Type      JobType         `json:"type" db:"type"`
	Status    JobStatus       `json:"status" db:"status"`
	Payload   json.RawMessage `json:"payload,omitempty" db:"payload"`
	Result    json.RawMessage `json:"result,omitempty" db:"result"`
	Error     *string         `json:"error,omitempty" db:"error"`
	CreatedAt time.Time       `json:"created_at" db:"created_at"`
	UpdatedAt time.Time       `json:"updated_at" db:"updated_at"`
}
