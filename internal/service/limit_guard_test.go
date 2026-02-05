package service

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

// TestInstanceLimitGuard_PreventsConcurrentAccess verifies that the guard
// serializes access for the same user while allowing different users to proceed.
func TestInstanceLimitGuard_PreventsConcurrentAccess(t *testing.T) {
	guard := NewInstanceLimitGuard()
	userID := uuid.New()

	var concurrent atomic.Int32
	var maxConcurrent atomic.Int32
	var wg sync.WaitGroup

	// Launch 10 concurrent operations for the same user
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			guard.WithLock(userID, func() error {
				// Track concurrency
				current := concurrent.Add(1)
				defer concurrent.Add(-1)

				// Update max concurrent
				for {
					old := maxConcurrent.Load()
					if current <= old || maxConcurrent.CompareAndSwap(old, current) {
						break
					}
				}

				// Simulate some work
				for j := 0; j < 1000; j++ {
					_ = j * j
				}

				return nil
			})
		}()
	}

	wg.Wait()

	// With per-user locking, max concurrent should be 1
	if maxConcurrent.Load() != 1 {
		t.Errorf("Expected max concurrent 1 (serialized), got %d", maxConcurrent.Load())
	}
}

// TestInstanceLimitGuard_AllowsDifferentUsers verifies that different users
// can proceed concurrently (they have separate locks).
func TestInstanceLimitGuard_AllowsDifferentUsers(t *testing.T) {
	guard := NewInstanceLimitGuard()

	user1 := uuid.New()
	user2 := uuid.New()

	// Verify that user1 and user2 get different locks
	lock1 := guard.getLock(user1)
	lock2 := guard.getLock(user2)

	if lock1 == lock2 {
		t.Error("Expected different locks for different users")
	}

	// Verify same user gets same lock
	lock1Again := guard.getLock(user1)
	if lock1 != lock1Again {
		t.Error("Expected same lock for same user")
	}
}

// TestInstanceLimitGuard_ErrorPropagation verifies that errors from the
// callback are properly returned.
func TestInstanceLimitGuard_ErrorPropagation(t *testing.T) {
	guard := NewInstanceLimitGuard()
	userID := uuid.New()

	err := guard.WithLock(userID, func() error {
		return ErrInstanceLimitExceeded
	})

	if err != ErrInstanceLimitExceeded {
		t.Errorf("Expected ErrInstanceLimitExceeded, got %v", err)
	}
}

// TestInstanceLimitGuard_SimulateRaceCondition simulates the race condition
// scenario and verifies the guard prevents it.
func TestInstanceLimitGuard_SimulateRaceCondition(t *testing.T) {
	guard := NewInstanceLimitGuard()
	userID := uuid.New()

	// Simulate: user has 2 instances, limit is 3
	// 5 concurrent requests try to create instances
	var instanceCount atomic.Int32
	instanceCount.Store(2)
	const maxInstances = 3

	var wg sync.WaitGroup
	var created atomic.Int32

	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			err := guard.WithLock(userID, func() error {
				// Check limit
				if instanceCount.Load() >= maxInstances {
					return ErrInstanceLimitExceeded
				}

				// "Create" instance
				instanceCount.Add(1)
				created.Add(1)
				return nil
			})

			if err != nil && err != ErrInstanceLimitExceeded {
				t.Errorf("Unexpected error: %v", err)
			}
		}()
	}

	wg.Wait()

	// Only 1 instance should have been created (3-2=1 slot available)
	if created.Load() != 1 {
		t.Errorf("Expected 1 instance created, got %d", created.Load())
	}

	// Final count should be exactly 3
	if instanceCount.Load() != 3 {
		t.Errorf("Expected final count 3, got %d", instanceCount.Load())
	}
}

// TestInstanceLimitGuard_WithoutGuard_RaceCondition demonstrates what happens
// WITHOUT the guard - a race condition occurs.
func TestInstanceLimitGuard_WithoutGuard_RaceCondition(t *testing.T) {
	// Simulate: user has 2 instances, limit is 3
	// 50 concurrent requests try to create instances WITHOUT locking
	var instanceCount atomic.Int32
	instanceCount.Store(2)
	const maxInstances = 3

	var wg sync.WaitGroup
	var created atomic.Int32

	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			// NO LOCK - this is the race condition!
			// Check limit
			if instanceCount.Load() >= maxInstances {
				return // "denied"
			}

			// "Create" instance - race happens here
			// Multiple goroutines can pass the check before any increments
			instanceCount.Add(1)
			created.Add(1)
		}()
	}

	wg.Wait()

	// Without locking, more than 1 instance will likely be created
	// This test demonstrates the race condition exists
	if created.Load() == 1 && instanceCount.Load() == 3 {
		t.Log("Lucky - no race occurred this time (rare)")
	} else {
		t.Logf("Race condition demonstrated: %d instances created, count=%d (expected 1 created, count=3)",
			created.Load(), instanceCount.Load())
	}
}
