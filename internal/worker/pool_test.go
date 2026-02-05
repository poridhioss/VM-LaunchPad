package worker

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestPool_MultipleWorkers tests that multiple workers process jobs concurrently.
// Demonstrates: Worker pool pattern with fan-out from shared channel.
func TestPool_MultipleWorkers(t *testing.T) {
	queue := NewJobQueue(20)
	var processed atomic.Int32
	var activeWorkers atomic.Int32
	var maxConcurrent atomic.Int32

	processor := func(ctx context.Context, job *Job) error {
		// Track concurrent workers
		current := activeWorkers.Add(1)
		for {
			old := maxConcurrent.Load()
			if current <= old || maxConcurrent.CompareAndSwap(old, current) {
				break
			}
		}

		// Simulate work
		time.Sleep(50 * time.Millisecond)

		activeWorkers.Add(-1)
		processed.Add(1)
		job.SetResult(map[string]string{"status": "done"})
		return nil
	}

	pool := NewPool(4, queue, processor)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool.Start(ctx)

	// Submit 8 jobs
	for i := 0; i < 8; i++ {
		job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{
			Name:         "test",
			InstanceType: "t2.micro",
		})
		queue.Submit(job)
	}

	// Wait for all jobs to complete
	time.Sleep(300 * time.Millisecond)

	if processed.Load() != 8 {
		t.Errorf("Expected 8 processed, got %d", processed.Load())
	}

	// Verify multiple workers ran concurrently
	if maxConcurrent.Load() < 2 {
		t.Errorf("Expected concurrent processing, max concurrent was %d", maxConcurrent.Load())
	}
}

// TestPool_GracefulShutdown tests that Shutdown waits for all workers to complete.
// Demonstrates: WaitGroup pattern for coordinating goroutine completion.
func TestPool_GracefulShutdown(t *testing.T) {
	queue := NewJobQueue(10)
	var processed atomic.Int32
	var inProgress atomic.Int32

	processor := func(ctx context.Context, job *Job) error {
		inProgress.Add(1)
		defer inProgress.Add(-1)

		// Long-running job
		select {
		case <-time.After(100 * time.Millisecond):
			processed.Add(1)
			job.SetResult(map[string]string{"status": "done"})
		case <-ctx.Done():
			// Context cancelled but we still count the work
			processed.Add(1)
		}
		return nil
	}

	pool := NewPool(2, queue, processor)

	ctx, cancel := context.WithCancel(context.Background())
	pool.Start(ctx)

	// Submit jobs
	for i := 0; i < 4; i++ {
		job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
		queue.Submit(job)
	}

	// Give workers time to pick up jobs
	time.Sleep(30 * time.Millisecond)

	// Cancel context and shutdown
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer shutdownCancel()

	pool.Shutdown(shutdownCtx)

	// After shutdown, no workers should be in progress
	if inProgress.Load() != 0 {
		t.Errorf("Expected 0 in-progress after shutdown, got %d", inProgress.Load())
	}
}

// TestPool_StartOnce tests that Start can only be called once.
func TestPool_StartOnce(t *testing.T) {
	queue := NewJobQueue(10)
	processor := func(ctx context.Context, job *Job) error {
		return nil
	}

	pool := NewPool(2, queue, processor)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// First start should work
	pool.Start(ctx)

	// Second start should be a no-op
	pool.Start(ctx)

	// Should still have only 2 workers
	if pool.WorkerCount() != 2 {
		t.Errorf("Expected 2 workers, got %d", pool.WorkerCount())
	}
}

// TestPool_ShutdownTimeout tests that shutdown respects timeout.
func TestPool_ShutdownTimeout(t *testing.T) {
	queue := NewJobQueue(10)

	processor := func(ctx context.Context, job *Job) error {
		// Very long job that ignores context
		time.Sleep(5 * time.Second)
		return nil
	}

	pool := NewPool(1, queue, processor)

	ctx, cancel := context.WithCancel(context.Background())
	pool.Start(ctx)

	// Submit a job
	job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
	queue.Submit(job)

	// Give worker time to start processing
	time.Sleep(20 * time.Millisecond)

	// Cancel and shutdown with short timeout
	cancel()

	start := time.Now()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer shutdownCancel()

	pool.Shutdown(shutdownCtx)
	elapsed := time.Since(start)

	// Shutdown should respect timeout (not wait full 5 seconds)
	if elapsed > 200*time.Millisecond {
		t.Errorf("Shutdown took too long: %v", elapsed)
	}
}

// TestPool_ConcurrentJobSubmission tests thread-safety during concurrent operations.
func TestPool_ConcurrentJobSubmission(t *testing.T) {
	queue := NewJobQueue(100)
	var processed atomic.Int32

	processor := func(ctx context.Context, job *Job) error {
		time.Sleep(10 * time.Millisecond)
		processed.Add(1)
		return nil
	}

	pool := NewPool(5, queue, processor)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool.Start(ctx)

	// Concurrent submissions from multiple goroutines
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
				queue.Submit(job)
			}
		}()
	}

	wg.Wait()

	// Wait for processing
	time.Sleep(500 * time.Millisecond)

	if processed.Load() != 50 {
		t.Errorf("Expected 50 processed, got %d", processed.Load())
	}
}

// TestPool_QueueLength tests that QueueLength reflects pending jobs.
func TestPool_QueueLength(t *testing.T) {
	queue := NewJobQueue(10)

	// Slow processor to let jobs accumulate
	processor := func(ctx context.Context, job *Job) error {
		time.Sleep(100 * time.Millisecond)
		return nil
	}

	pool := NewPool(1, queue, processor)

	// Submit jobs before starting pool
	for i := 0; i < 5; i++ {
		job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
		queue.Submit(job)
	}

	if pool.QueueLength() != 5 {
		t.Errorf("Expected queue length 5, got %d", pool.QueueLength())
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool.Start(ctx)

	// After processing starts, queue should decrease
	time.Sleep(150 * time.Millisecond)

	if pool.QueueLength() >= 5 {
		t.Errorf("Expected queue to decrease, still at %d", pool.QueueLength())
	}
}
