package worker

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/minha/ec2-idp/internal/models"
	"github.com/minha/ec2-idp/internal/repository"
	"github.com/minha/ec2-idp/internal/service"
)

// Processor handles the actual execution of jobs.
// It bridges the job queue with the instance service.
type Processor struct {
	instanceRepo repository.InstanceRepository
	userRepo     repository.UserRepository
	ec2Client    service.EC2Client
	limitGuard   *service.InstanceLimitGuard
}

// NewProcessor creates a new job processor.
func NewProcessor(
	instanceRepo repository.InstanceRepository,
	userRepo repository.UserRepository,
	ec2Client service.EC2Client,
) *Processor {
	return &Processor{
		instanceRepo: instanceRepo,
		userRepo:     userRepo,
		ec2Client:    ec2Client,
		limitGuard:   service.NewInstanceLimitGuard(),
	}
}

// Process executes a job based on its type.
// This is the ProcessorFunc that gets passed to JobQueue.StartProcessor.
func (p *Processor) Process(ctx context.Context, job *Job) error {
	switch job.Type {
	case JobTypeLaunch:
		return p.processLaunch(ctx, job)
	case JobTypeStart:
		return p.processStart(ctx, job)
	case JobTypeStop:
		return p.processStop(ctx, job)
	case JobTypeTerminate:
		return p.processTerminate(ctx, job)
	default:
		return fmt.Errorf("unknown job type: %s", job.Type)
	}
}

func (p *Processor) processLaunch(ctx context.Context, job *Job) error {
	payload, err := job.ParseLaunchPayload()
	if err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}

	// Validate instance type
	if !models.IsValidInstanceType(payload.InstanceType) {
		return errors.New("invalid instance type")
	}

	var instance *models.Instance
	var awsInstanceID string

	// Use limit guard to prevent race condition on instance count check
	// This ensures only one launch job per user runs at a time
	err = p.limitGuard.WithLock(job.UserID, func() error {
		// Get user to check limits (inside lock)
		user, err := p.userRepo.GetByID(ctx, job.UserID)
		if err != nil {
			return fmt.Errorf("user not found: %w", err)
		}

		// Check instance limit (inside lock)
		count, err := p.instanceRepo.CountByUser(ctx, job.UserID)
		if err != nil {
			return fmt.Errorf("failed to count instances: %w", err)
		}
		if count >= user.MaxInstances {
			return service.ErrInstanceLimitExceeded
		}

		// Launch via EC2 (mock or real)
		awsInstanceID, err = p.ec2Client.LaunchInstance(ctx, payload.InstanceType, payload.Name)
		if err != nil {
			return fmt.Errorf("EC2 launch failed: %w", err)
		}

		// Create instance record (inside lock to prevent count race)
		instance = &models.Instance{
			UserID:        job.UserID,
			AWSInstanceID: awsInstanceID,
			InstanceType:  payload.InstanceType,
			Name:          payload.Name,
			Status:        models.StatusRunning,
		}

		if err := p.instanceRepo.Create(ctx, instance); err != nil {
			return fmt.Errorf("failed to save instance: %w", err)
		}

		return nil
	})

	if err != nil {
		return err
	}

	// Set job result
	result := LaunchResult{
		InstanceID:    instance.ID,
		AWSInstanceID: awsInstanceID,
		Status:        string(models.StatusRunning),
	}
	return job.SetResult(result)
}

func (p *Processor) processStart(ctx context.Context, job *Job) error {
	payload, err := job.ParseInstancePayload()
	if err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}

	instance, err := p.instanceRepo.GetByID(ctx, payload.InstanceID)
	if err != nil {
		return fmt.Errorf("instance not found: %w", err)
	}

	// Verify ownership
	if instance.UserID != job.UserID {
		return errors.New("instance not found")
	}

	if instance.Status != models.StatusStopped {
		return errors.New("instance must be stopped to start")
	}

	// Start via EC2
	if err := p.ec2Client.StartInstance(ctx, instance.AWSInstanceID); err != nil {
		return fmt.Errorf("EC2 start failed: %w", err)
	}

	// Update status
	if err := p.instanceRepo.UpdateStatus(ctx, instance.ID, models.StatusRunning); err != nil {
		return fmt.Errorf("failed to update status: %w", err)
	}

	return job.SetResult(map[string]string{
		"instance_id": instance.ID.String(),
		"status":      string(models.StatusRunning),
	})
}

func (p *Processor) processStop(ctx context.Context, job *Job) error {
	payload, err := job.ParseInstancePayload()
	if err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}

	instance, err := p.instanceRepo.GetByID(ctx, payload.InstanceID)
	if err != nil {
		return fmt.Errorf("instance not found: %w", err)
	}

	// Verify ownership
	if instance.UserID != job.UserID {
		return errors.New("instance not found")
	}

	if instance.Status != models.StatusRunning {
		return errors.New("instance must be running to stop")
	}

	// Stop via EC2
	if err := p.ec2Client.StopInstance(ctx, instance.AWSInstanceID); err != nil {
		return fmt.Errorf("EC2 stop failed: %w", err)
	}

	// Update status
	if err := p.instanceRepo.UpdateStatus(ctx, instance.ID, models.StatusStopped); err != nil {
		return fmt.Errorf("failed to update status: %w", err)
	}

	return job.SetResult(map[string]string{
		"instance_id": instance.ID.String(),
		"status":      string(models.StatusStopped),
	})
}

func (p *Processor) processTerminate(ctx context.Context, job *Job) error {
	payload, err := job.ParseInstancePayload()
	if err != nil {
		return fmt.Errorf("invalid payload: %w", err)
	}

	instance, err := p.instanceRepo.GetByID(ctx, payload.InstanceID)
	if err != nil {
		return fmt.Errorf("instance not found: %w", err)
	}

	// Verify ownership
	if instance.UserID != job.UserID {
		return errors.New("instance not found")
	}

	if instance.Status == models.StatusTerminated {
		return errors.New("instance already terminated")
	}

	// Terminate via EC2
	if err := p.ec2Client.TerminateInstance(ctx, instance.AWSInstanceID); err != nil {
		return fmt.Errorf("EC2 terminate failed: %w", err)
	}

	// Update status
	if err := p.instanceRepo.UpdateStatus(ctx, instance.ID, models.StatusTerminated); err != nil {
		return fmt.Errorf("failed to update status: %w", err)
	}

	return job.SetResult(map[string]string{
		"instance_id": instance.ID.String(),
		"status":      string(models.StatusTerminated),
	})
}

// CreateLaunchJob creates a job for launching a new instance.
func CreateLaunchJob(userID uuid.UUID, name, instanceType string) (*Job, error) {
	return NewJob(userID, JobTypeLaunch, LaunchPayload{
		Name:         name,
		InstanceType: instanceType,
	})
}

// CreateStartJob creates a job for starting an instance.
func CreateStartJob(userID, instanceID uuid.UUID) (*Job, error) {
	return NewJob(userID, JobTypeStart, InstancePayload{InstanceID: instanceID})
}

// CreateStopJob creates a job for stopping an instance.
func CreateStopJob(userID, instanceID uuid.UUID) (*Job, error) {
	return NewJob(userID, JobTypeStop, InstancePayload{InstanceID: instanceID})
}

// CreateTerminateJob creates a job for terminating an instance.
func CreateTerminateJob(userID, instanceID uuid.UUID) (*Job, error) {
	return NewJob(userID, JobTypeTerminate, InstancePayload{InstanceID: instanceID})
}
