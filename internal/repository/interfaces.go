package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/minha/ec2-idp/internal/models"
)

type InstanceRepository interface {
	Create(ctx context.Context, instance *models.Instance) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.Instance, error)
	ListAll(ctx context.Context) ([]*models.Instance, error)
	Update(ctx context.Context, instance *models.Instance) error
	Delete(ctx context.Context, id uuid.UUID) error
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.InstanceStatus) error
}
