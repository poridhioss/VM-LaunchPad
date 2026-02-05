package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AuditAction string

const (
	ActionLaunch    AuditAction = "launch"
	ActionStart     AuditAction = "start"
	ActionStop      AuditAction = "stop"
	ActionTerminate AuditAction = "terminate"
)

type AuditLog struct {
	ID         uuid.UUID       `json:"id" db:"id"`
	UserID     uuid.UUID       `json:"user_id" db:"user_id"`
	Action     AuditAction     `json:"action" db:"action"`
	InstanceID *uuid.UUID      `json:"instance_id,omitempty" db:"instance_id"`
	Details    json.RawMessage `json:"details,omitempty" db:"details"`
	CreatedAt  time.Time       `json:"created_at" db:"created_at"`
}

type CreateAuditLogRequest struct {
	UserID     uuid.UUID
	Action     AuditAction
	InstanceID *uuid.UUID
	Details    map[string]interface{}
}
