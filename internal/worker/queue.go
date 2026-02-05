package worker

import (
	"context"
	"log"
	"sync"

	"github.com/google/uuid"
)

// JobQueue manages async job processing using channels.
//
// Concurrency Pattern: Buffered Channels
// - jobs channel acts as a queue between producers (API) and consumers (processor)
// - Buffered channel allows API to return immediately without blocking
// - Select statement enables graceful shutdown
type JobQueue struct {
	jobs    chan *Job                  // Buffered channel for job queue
	results map[uuid.UUID]*Job         // Store job results (protected by mutex)
	mu      sync.RWMutex               // Protects results map
	size    int                        // Queue size
}

// NewJobQueue creates a new job queue with the specified buffer size.
// The buffer size determines how many jobs can be queued before blocking.
func NewJobQueue(size int) *JobQueue {
	return &JobQueue{
		jobs:    make(chan *Job, size), // Buffered channel
		results: make(map[uuid.UUID]*Job),
		size:    size,
	}
}

// Submit adds a job to the queue.
// Returns immediately if queue has space (non-blocking for buffered channel).
// Blocks if queue is full (backpressure).
//
// Channel Operation: Send
// - jobs <- job sends the job into the channel
// - With buffered channel, this is non-blocking until buffer is full
func (q *JobQueue) Submit(job *Job) {
	// Store initial job state
	q.mu.Lock()
	q.results[job.ID] = job
	q.mu.Unlock()

	// Send to channel (may block if queue is full)
	q.jobs <- job
	log.Printf("[JobQueue] Job %s submitted (type: %s)", job.ID, job.Type)
}

// TrySubmit attempts to submit a job without blocking.
// Returns false if the queue is full.
//
// Channel Operation: Select with Default
// - select allows non-blocking channel operations
// - default case executes if channel operation would block
func (q *JobQueue) TrySubmit(job *Job) bool {
	q.mu.Lock()
	q.results[job.ID] = job
	q.mu.Unlock()

	select {
	case q.jobs <- job:
		log.Printf("[JobQueue] Job %s submitted (type: %s)", job.ID, job.Type)
		return true
	default:
		// Queue is full, remove from results
		q.mu.Lock()
		delete(q.results, job.ID)
		q.mu.Unlock()
		log.Printf("[JobQueue] Queue full, job %s rejected", job.ID)
		return false
	}
}

// GetJob retrieves a job's current state by ID.
// Thread-safe read operation.
func (q *JobQueue) GetJob(id uuid.UUID) (*Job, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	job, ok := q.results[id]
	return job, ok
}

// UpdateJob updates a job's state in the results map.
// Called by the processor after job completion.
func (q *JobQueue) UpdateJob(job *Job) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.results[job.ID] = job
}

// Jobs returns the receive-only channel for consuming jobs.
// This enforces that only the processor can receive from the channel.
//
// Channel Direction: Receive-only (<-chan)
// - Restricts channel to receive operations only
// - Compile-time safety against accidental sends
func (q *JobQueue) Jobs() <-chan *Job {
	return q.jobs
}

// Close closes the jobs channel.
// Should be called during shutdown to signal processors to stop.
func (q *JobQueue) Close() {
	close(q.jobs)
}

// Len returns the current number of jobs in the queue.
func (q *JobQueue) Len() int {
	return len(q.jobs)
}

// Cap returns the capacity of the job queue.
func (q *JobQueue) Cap() int {
	return q.size
}

// ProcessorFunc is a function that processes a single job.
type ProcessorFunc func(ctx context.Context, job *Job) error

// StartProcessor starts a goroutine that processes jobs from the queue.
// Returns when the context is cancelled or the jobs channel is closed.
//
// Concurrency Pattern: Select Statement
// - select waits on multiple channel operations
// - Enables graceful shutdown via context cancellation
// - Handles both job processing and shutdown signals
func (q *JobQueue) StartProcessor(ctx context.Context, processor ProcessorFunc) {
	go func() {
		log.Println("[JobQueue] Processor started")
		for {
			select {
			case <-ctx.Done():
				// Context cancelled - shutdown
				log.Println("[JobQueue] Processor stopping (context cancelled)")
				return

			case job, ok := <-q.jobs:
				if !ok {
					// Channel closed - shutdown
					log.Println("[JobQueue] Processor stopping (channel closed)")
					return
				}

				// Process the job
				log.Printf("[JobQueue] Processing job %s (type: %s)", job.ID, job.Type)
				job.SetProcessing()
				q.UpdateJob(job)

				if err := processor(ctx, job); err != nil {
					job.SetError(err.Error())
					log.Printf("[JobQueue] Job %s failed: %v", job.ID, err)
				} else {
					log.Printf("[JobQueue] Job %s completed", job.ID)
				}

				q.UpdateJob(job)
			}
		}
	}()
}
