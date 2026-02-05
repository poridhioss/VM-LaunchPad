package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/minha/ec2-idp/internal/models"
	"github.com/minha/ec2-idp/internal/repository"
)

var (
	ErrInstanceLimitExceeded = errors.New("instance limit exceeded")
	ErrInvalidInstanceType   = errors.New("invalid instance type")
	ErrInvalidOperation      = errors.New("invalid operation for current instance state")
)

type InstanceService struct {
	instanceRepo repository.InstanceRepository
	ec2Client    EC2Client
}

func NewInstanceService(repo repository.InstanceRepository, ec2 EC2Client) *InstanceService {
	return &InstanceService{
		instanceRepo: repo,
		ec2Client:    ec2,
	}
}

func (s *InstanceService) Launch(ctx context.Context, user *models.User, req *models.CreateInstanceRequest) (*models.Instance, error) {
	// Validate instance type
	if !models.IsValidInstanceType(req.InstanceType) {
		return nil, ErrInvalidInstanceType
	}

	// Check instance limit
	count, err := s.instanceRepo.CountByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if count >= user.MaxInstances {
		return nil, ErrInstanceLimitExceeded
	}

	// Launch via EC2 (mock)
	awsInstanceID, err := s.ec2Client.LaunchInstance(ctx, req.InstanceType, req.Name)
	if err != nil {
		return nil, err
	}

	// Create instance record
	instance := &models.Instance{
		UserID:        user.ID,
		AWSInstanceID: awsInstanceID,
		InstanceType:  req.InstanceType,
		Name:          req.Name,
		Status:        models.StatusRunning,
	}

	if err := s.instanceRepo.Create(ctx, instance); err != nil {
		return nil, err
	}

	return instance, nil
}

func (s *InstanceService) Get(ctx context.Context, userID, instanceID uuid.UUID) (*models.Instance, error) {
	instance, err := s.instanceRepo.GetByID(ctx, instanceID)
	if err != nil {
		return nil, err
	}

	// Ensure user owns this instance
	if instance.UserID != userID {
		return nil, repository.ErrInstanceNotFound
	}

	return instance, nil
}

func (s *InstanceService) List(ctx context.Context, userID uuid.UUID) ([]*models.Instance, error) {
	return s.instanceRepo.List(ctx, userID)
}

func (s *InstanceService) Start(ctx context.Context, userID, instanceID uuid.UUID) (*models.Instance, error) {
	instance, err := s.Get(ctx, userID, instanceID)
	if err != nil {
		return nil, err
	}

	if instance.Status != models.StatusStopped {
		return nil, ErrInvalidOperation
	}

	// Start via EC2
	if err := s.ec2Client.StartInstance(ctx, instance.AWSInstanceID); err != nil {
		return nil, err
	}

	// Update status
	if err := s.instanceRepo.UpdateStatus(ctx, instanceID, models.StatusRunning); err != nil {
		return nil, err
	}

	instance.Status = models.StatusRunning
	return instance, nil
}

func (s *InstanceService) Stop(ctx context.Context, userID, instanceID uuid.UUID) (*models.Instance, error) {
	instance, err := s.Get(ctx, userID, instanceID)
	if err != nil {
		return nil, err
	}

	if instance.Status != models.StatusRunning {
		return nil, ErrInvalidOperation
	}

	// Stop via EC2
	if err := s.ec2Client.StopInstance(ctx, instance.AWSInstanceID); err != nil {
		return nil, err
	}

	// Update status
	if err := s.instanceRepo.UpdateStatus(ctx, instanceID, models.StatusStopped); err != nil {
		return nil, err
	}

	instance.Status = models.StatusStopped
	return instance, nil
}

func (s *InstanceService) Terminate(ctx context.Context, userID, instanceID uuid.UUID) error {
	instance, err := s.Get(ctx, userID, instanceID)
	if err != nil {
		return err
	}

	if instance.Status == models.StatusTerminated {
		return ErrInvalidOperation
	}

	// Terminate via EC2
	if err := s.ec2Client.TerminateInstance(ctx, instance.AWSInstanceID); err != nil {
		return err
	}

	// Update status
	return s.instanceRepo.UpdateStatus(ctx, instanceID, models.StatusTerminated)
}
