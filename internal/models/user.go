package models

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID           uuid.UUID `json:"id" db:"id"`
	Email        string    `json:"email" db:"email"`
	Name         string    `json:"name" db:"name"`
	APIKey       string    `json:"-" db:"api_key"` // Never expose in JSON
	MaxInstances int       `json:"max_instances" db:"max_instances"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time `json:"updated_at" db:"updated_at"`
}

type CreateUserRequest struct {
	Email        string `json:"email" validate:"required,email"`
	Name         string `json:"name" validate:"required,min=1,max=100"`
	MaxInstances int    `json:"max_instances" validate:"omitempty,min=1,max=10"`
}
