package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/minha/ec2-idp/internal/api/response"
)

// userLimit tracks request count for a single user within a time window
type userLimit struct {
	count       int
	windowStart time.Time
}

// RateLimiter implements per-user rate limiting using a sliding window algorithm.
// It uses sync.RWMutex to protect concurrent access to the shared state.
//
// Concurrency Pattern: Mutex
// - mu protects the users map from concurrent read/write
// - RWMutex allows multiple concurrent reads (checking limits) but exclusive writes (updating counts)
type RateLimiter struct {
	mu     sync.RWMutex       // Protects the users map
	users  map[string]*userLimit
	rate   int           // Max requests per window
	window time.Duration // Time window duration
}

// NewRateLimiter creates a new rate limiter.
// rate: maximum number of requests allowed per window
// window: duration of the sliding window
func NewRateLimiter(rate int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		users:  make(map[string]*userLimit),
		rate:   rate,
		window: window,
	}
}

// Allow checks if a request from the given user should be allowed.
// Returns true if the request is within rate limits, false otherwise.
//
// Thread-safe: Uses mutex to protect shared state.
func (r *RateLimiter) Allow(userID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	limit, exists := r.users[userID]

	// New user or window expired - reset the counter
	if !exists || now.Sub(limit.windowStart) > r.window {
		r.users[userID] = &userLimit{
			count:       1,
			windowStart: now,
		}
		return true
	}

	// Within window - check if under limit
	if limit.count >= r.rate {
		return false // Rate limit exceeded
	}

	// Increment counter
	limit.count++
	return true
}

// GetRemaining returns the remaining requests for a user in the current window.
// Thread-safe: Uses RLock for read-only access (allows concurrent reads).
func (r *RateLimiter) GetRemaining(userID string) int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	limit, exists := r.users[userID]
	if !exists {
		return r.rate
	}

	// Check if window expired
	if time.Since(limit.windowStart) > r.window {
		return r.rate
	}

	remaining := r.rate - limit.count
	if remaining < 0 {
		return 0
	}
	return remaining
}

// Reset clears all rate limit data. Useful for testing.
func (r *RateLimiter) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users = make(map[string]*userLimit)
}

// Cleanup removes expired entries to prevent memory leaks.
// Should be called periodically in production.
func (r *RateLimiter) Cleanup() {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	for userID, limit := range r.users {
		if now.Sub(limit.windowStart) > r.window {
			delete(r.users, userID)
		}
	}
}

// StartCleanup starts a background goroutine that periodically cleans up expired entries.
// Returns a stop function to cancel the cleanup routine.
func (r *RateLimiter) StartCleanup(interval time.Duration) func() {
	ticker := time.NewTicker(interval)
	done := make(chan struct{})

	go func() {
		for {
			select {
			case <-ticker.C:
				r.Cleanup()
			case <-done:
				ticker.Stop()
				return
			}
		}
	}()

	return func() {
		close(done)
	}
}

// Middleware returns an HTTP middleware that enforces rate limiting.
// Requires auth middleware to run first (needs user in context).
func (r *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		user := GetUser(req.Context())
		if user == nil {
			// No user in context - let auth middleware handle it
			next.ServeHTTP(w, req)
			return
		}

		if !r.Allow(user.ID.String()) {
			response.Error(w, http.StatusTooManyRequests, "Rate limit exceeded. Try again later.", "RATE_LIMITED")
			return
		}

		// Add rate limit headers
		remaining := r.GetRemaining(user.ID.String())
		w.Header().Set("X-RateLimit-Limit", formatInt(r.rate))
		w.Header().Set("X-RateLimit-Remaining", formatInt(remaining))

		next.ServeHTTP(w, req)
	})
}

func formatInt(n int) string {
	return strconv.Itoa(n)
}
