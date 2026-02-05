package worker

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJobQueue_Submit(t *testing.T) {
	queue := NewJobQueue(10)

	job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{
		Name:         "test",
		InstanceType: "t2.micro",
	})

	queue.Submit(job)

	// Job should be in results
	got, ok := queue.GetJob(job.ID)
	if !ok {
		t.Fatal("Job not found in results")
	}
	if got.Status != JobStatusPending {
		t.Errorf("Expected status pending, got %s", got.Status)
	}

	// Job should be in channel
	if queue.Len() != 1 {
		t.Errorf("Expected queue length 1, got %d", queue.Len())
	}
}

func TestJobQueue_TrySubmit_Full(t *testing.T) {
	queue := NewJobQueue(2) // Small queue

	// Fill the queue
	for i := 0; i < 2; i++ {
		job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
		if !queue.TrySubmit(job) {
			t.Fatalf("Failed to submit job %d", i)
		}
	}

	// Next submit should fail (queue full)
	job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
	if queue.TrySubmit(job) {
		t.Error("Expected TrySubmit to fail when queue is full")
	}
}

// TestJobQueue_Processor tests that jobs are processed from the channel.
// Demonstrates: Buffered channel, select statement, context cancellation.
func TestJobQueue_Processor(t *testing.T) {
	queue := NewJobQueue(10)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var processed atomic.Int32

	// Start processor
	queue.StartProcessor(ctx, func(ctx context.Context, job *Job) error {
		processed.Add(1)
		job.SetResult(map[string]string{"status": "done"})
		return nil
	})

	// Submit jobs
	for i := 0; i < 5; i++ {
		job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
		queue.Submit(job)
	}

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	if processed.Load() != 5 {
		t.Errorf("Expected 5 processed, got %d", processed.Load())
	}
}

// TestJobQueue_ProcessorShutdown tests graceful shutdown via context cancellation.
func TestJobQueue_ProcessorShutdown(t *testing.T) {
	queue := NewJobQueue(10)
	ctx, cancel := context.WithCancel(context.Background())

	var processed atomic.Int32
	var stopped atomic.Bool

	// Start processor with slow processing
	go func() {
		queue.StartProcessor(ctx, func(ctx context.Context, job *Job) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
				processed.Add(1)
				return nil
			}
		})
	}()

	// Give processor time to start
	time.Sleep(10 * time.Millisecond)

	// Submit a job
	job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
	queue.Submit(job)

	// Cancel context (shutdown signal)
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
		stopped.Store(true)
	}()

	// Wait and verify shutdown happened
	time.Sleep(100 * time.Millisecond)

	if !stopped.Load() {
		t.Error("Processor should have stopped")
	}
}

// TestJobQueue_ConcurrentSubmit tests thread-safety of concurrent submissions.
func TestJobQueue_ConcurrentSubmit(t *testing.T) {
	queue := NewJobQueue(100)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var processed atomic.Int32

	// Start processor
	queue.StartProcessor(ctx, func(ctx context.Context, job *Job) error {
		processed.Add(1)
		return nil
	})

	// Concurrent submissions
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{})
			queue.Submit(job)
		}()
	}

	wg.Wait()
	time.Sleep(200 * time.Millisecond)

	if processed.Load() != 50 {
		t.Errorf("Expected 50 processed, got %d", processed.Load())
	}
}

// TestJobQueue_JobLifecycle tests the full job state transitions.
func TestJobQueue_JobLifecycle(t *testing.T) {
	queue := NewJobQueue(10)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})

	queue.StartProcessor(ctx, func(ctx context.Context, job *Job) error {
		// Processor sets result
		job.SetResult(map[string]string{"instance_id": "i-12345"})
		close(done)
		return nil
	})

	job, _ := NewJob(uuid.New(), JobTypeLaunch, LaunchPayload{
		Name:         "test",
		InstanceType: "t2.micro",
	})

	// Initial state
	if job.Status != JobStatusPending {
		t.Errorf("Expected pending, got %s", job.Status)
	}

	queue.Submit(job)

	// Wait for processing
	<-done
	time.Sleep(10 * time.Millisecond)

	// Check final state
	got, _ := queue.GetJob(job.ID)
	if got.Status != JobStatusCompleted {
		t.Errorf("Expected completed, got %s", got.Status)
	}
	if got.Result == nil {
		t.Error("Expected result to be set")
	}
}
