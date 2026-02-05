package middleware

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRateLimiter_Basic(t *testing.T) {
	limiter := NewRateLimiter(3, time.Minute)

	// First 3 requests should be allowed
	for i := 0; i < 3; i++ {
		if !limiter.Allow("user1") {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// 4th request should be denied
	if limiter.Allow("user1") {
		t.Error("4th request should be denied")
	}

	// Different user should still be allowed
	if !limiter.Allow("user2") {
		t.Error("Different user should be allowed")
	}
}

func TestRateLimiter_WindowExpiry(t *testing.T) {
	// Short window for testing
	limiter := NewRateLimiter(2, 100*time.Millisecond)

	// Use up the limit
	limiter.Allow("user1")
	limiter.Allow("user1")

	if limiter.Allow("user1") {
		t.Error("Should be rate limited")
	}

	// Wait for window to expire
	time.Sleep(150 * time.Millisecond)

	// Should be allowed again
	if !limiter.Allow("user1") {
		t.Error("Should be allowed after window expires")
	}
}

func TestRateLimiter_GetRemaining(t *testing.T) {
	limiter := NewRateLimiter(5, time.Minute)

	// New user should have full quota
	if remaining := limiter.GetRemaining("user1"); remaining != 5 {
		t.Errorf("Expected 5 remaining, got %d", remaining)
	}

	// After 2 requests
	limiter.Allow("user1")
	limiter.Allow("user1")

	if remaining := limiter.GetRemaining("user1"); remaining != 3 {
		t.Errorf("Expected 3 remaining, got %d", remaining)
	}
}

// TestRateLimiter_Concurrent tests thread-safety with concurrent access.
// This is the KEY TEST for verifying mutex correctness.
//
// What we're testing:
// - Multiple goroutines hitting the same user's limit concurrently
// - The total allowed requests should EXACTLY equal the rate limit
// - Without proper mutex, we'd see race conditions and incorrect counts
func TestRateLimiter_Concurrent(t *testing.T) {
	limiter := NewRateLimiter(10, time.Minute)

	var wg sync.WaitGroup
	var allowed atomic.Int32
	var denied atomic.Int32

	// Launch 100 goroutines all trying to use the same user's quota
	numGoroutines := 100
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if limiter.Allow("user1") {
				allowed.Add(1)
			} else {
				denied.Add(1)
			}
		}()
	}

	wg.Wait()

	// Exactly 10 should be allowed (the rate limit)
	if allowed.Load() != 10 {
		t.Errorf("Expected exactly 10 allowed, got %d", allowed.Load())
	}

	// 90 should be denied
	if denied.Load() != 90 {
		t.Errorf("Expected 90 denied, got %d", denied.Load())
	}
}

// TestRateLimiter_ConcurrentMultipleUsers tests concurrent access from multiple users.
// Each user should get their own independent quota.
func TestRateLimiter_ConcurrentMultipleUsers(t *testing.T) {
	limiter := NewRateLimiter(5, time.Minute)

	var wg sync.WaitGroup
	results := make(map[string]*atomic.Int32)

	users := []string{"user1", "user2", "user3"}
	for _, u := range users {
		results[u] = &atomic.Int32{}
	}

	// Each user sends 20 concurrent requests
	for _, user := range users {
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(u string) {
				defer wg.Done()
				if limiter.Allow(u) {
					results[u].Add(1)
				}
			}(user)
		}
	}

	wg.Wait()

	// Each user should have exactly 5 allowed (independent quotas)
	for _, user := range users {
		allowed := results[user].Load()
		if allowed != 5 {
			t.Errorf("User %s: expected 5 allowed, got %d", user, allowed)
		}
	}
}

// TestRateLimiter_ConcurrentReadWrite tests concurrent Allow() and GetRemaining() calls.
// This tests RWMutex behavior - reads shouldn't block each other.
func TestRateLimiter_ConcurrentReadWrite(t *testing.T) {
	limiter := NewRateLimiter(100, time.Minute)

	var wg sync.WaitGroup

	// Writers (Allow calls)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			limiter.Allow("user1")
		}()
	}

	// Readers (GetRemaining calls)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = limiter.GetRemaining("user1")
		}()
	}

	wg.Wait()

	// Should complete without deadlock or panic
	// Final remaining should be 50 (100 - 50 allows)
	remaining := limiter.GetRemaining("user1")
	if remaining != 50 {
		t.Errorf("Expected 50 remaining, got %d", remaining)
	}
}

func TestRateLimiter_Cleanup(t *testing.T) {
	limiter := NewRateLimiter(5, 50*time.Millisecond)

	// Add some users
	limiter.Allow("user1")
	limiter.Allow("user2")

	// Wait for window to expire
	time.Sleep(100 * time.Millisecond)

	// Cleanup should remove expired entries
	limiter.Cleanup()

	// New requests should work (entries were cleaned up)
	if !limiter.Allow("user1") {
		t.Error("Should be allowed after cleanup")
	}
}

// BenchmarkRateLimiter_Allow benchmarks the Allow operation under contention.
func BenchmarkRateLimiter_Allow(b *testing.B) {
	limiter := NewRateLimiter(1000000, time.Hour) // High limit so we don't hit it

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			limiter.Allow("user1")
		}
	})
}
