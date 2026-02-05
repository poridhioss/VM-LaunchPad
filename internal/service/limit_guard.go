package service

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/minha/ec2-idp/internal/repository"
)

// ErrInstanceLimitExceeded is defined in instance_service.go

// InstanceLimitGuard prevents race conditions when checking instance limits.
//
// Concurrency Pattern: Fine-grained Locking (Lock Striping)
// - One mutex per user instead of a global mutex
// - Different users can create instances concurrently
// - Same user's concurrent requests are serialized
type InstanceLimitGuard struct {
	locks map[uuid.UUID]*sync.Mutex
	mu    sync.Mutex // protects the locks map
}

// NewInstanceLimitGuard creates a new instance limit guard.
func NewInstanceLimitGuard() *InstanceLimitGuard {
	return &InstanceLimitGuard{
		locks: make(map[uuid.UUID]*sync.Mutex),
	}
}

// getLock returns the mutex for a specific user, creating one if needed.
func (g *InstanceLimitGuard) getLock(userID uuid.UUID) *sync.Mutex {
	g.mu.Lock()
	defer g.mu.Unlock()

	if lock, ok := g.locks[userID]; ok {
		return lock
	}

	lock := &sync.Mutex{}
	g.locks[userID] = lock
	return lock
}

// WithLock executes the function while holding the user's lock.
// This ensures only one instance creation runs at a time per user.
func (g *InstanceLimitGuard) WithLock(userID uuid.UUID, fn func() error) error {
	lock := g.getLock(userID)
	lock.Lock()
	defer lock.Unlock()
	return fn()
}

// CheckAndReserve checks if the user can create an instance and reserves the slot.
// Returns nil if allowed, ErrInstanceLimitExceeded if limit reached.
//
// Usage:
//
//	err := guard.CheckAndReserve(ctx, userID, userRepo, instanceRepo)
//	if err != nil {
//	    return err // limit exceeded
//	}
//	// proceed with instance creation
func (g *InstanceLimitGuard) CheckAndReserve(
	ctx context.Context,
	userID uuid.UUID,
	userRepo repository.UserRepository,
	instanceRepo repository.InstanceRepository,
) error {
	return g.WithLock(userID, func() error {
		// Get user's max instances limit
		user, err := userRepo.GetByID(ctx, userID)
		if err != nil {
			return err
		}

		// Count current instances (excluding terminated)
		count, err := instanceRepo.CountByUser(ctx, userID)
		if err != nil {
			return err
		}

		if count >= user.MaxInstances {
			return ErrInstanceLimitExceeded
		}

		return nil
	})
}
