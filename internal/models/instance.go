package models

import (
	"time"

	"github.com/google/uuid"
)

type InstanceStatus string

const (
	StatusPending    InstanceStatus = "pending"
	StatusRunning    InstanceStatus = "running"
	StatusStopped    InstanceStatus = "stopped"
	StatusTerminated InstanceStatus = "terminated"
)

type Instance struct {
	ID            uuid.UUID      `json:"id" db:"id"`
	UserID        uuid.UUID      `json:"user_id" db:"user_id"`
	AWSInstanceID string         `json:"aws_instance_id" db:"aws_instance_id"`
	InstanceType  string         `json:"instance_type" db:"instance_type"`
	Name          string         `json:"name" db:"name"`
	Status        InstanceStatus `json:"status" db:"status"`
	CreatedAt     time.Time      `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at" db:"updated_at"`
}

type CreateInstanceRequest struct {
	Name         string `json:"name" validate:"required,min=1,max=100"`
	InstanceType string `json:"instance_type" validate:"required"`
}

type UpdateInstanceRequest struct {
	AWSInstanceID string         `json:"aws_instance_id,omitempty"`
	Status        InstanceStatus `json:"status,omitempty"`
}

// AllowedInstanceTypes defines the valid instance types
var AllowedInstanceTypes = map[string]bool{
	"t2.micro":  true,
	"t2.small":  true,
	"t2.medium": true,
	"t3.small":  true,
	"t3.medium": true,
}

func IsValidInstanceType(instanceType string) bool {
	return AllowedInstanceTypes[instanceType]
}
