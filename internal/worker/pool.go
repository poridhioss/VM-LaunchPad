package worker

import (
	"context"
	"log"
	"sync"
)

// Pool manages a pool of workers that process jobs concurrently.
//
// Concurrency Pattern: Worker Pool with WaitGroup
// - Fixed number of workers (goroutines) process jobs from a shared channel
// - WaitGroup tracks active workers for graceful shutdown
// - All workers read from the same channel (fan-out)
type Pool struct {
	numWorkers int
	queue      *JobQueue
	processor  ProcessorFunc
	wg         sync.WaitGroup
	started    bool
	mu         sync.Mutex
}

// NewPool creates a new worker pool.
// numWorkers: number of concurrent workers processing jobs
// queue: the job queue to read from
// processor: function that processes each job
func NewPool(numWorkers int, queue *JobQueue, processor ProcessorFunc) *Pool {
	return &Pool{
		numWorkers: numWorkers,
		queue:      queue,
		processor:  processor,
	}
}

// Start launches all workers.
// Each worker runs in its own goroutine and processes jobs from the queue.
//
// WaitGroup Pattern:
// 1. wg.Add(1) before starting each goroutine
// 2. defer wg.Done() inside each goroutine
// 3. wg.Wait() in Shutdown() to wait for all workers
func (p *Pool) Start(ctx context.Context) {
	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		return
	}
	p.started = true
	p.mu.Unlock()

	log.Printf("[WorkerPool] Starting %d workers", p.numWorkers)

	for i := 0; i < p.numWorkers; i++ {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}
}

// worker is the main loop for each worker goroutine.
// It reads jobs from the queue and processes them until shutdown.
func (p *Pool) worker(ctx context.Context, id int) {
	defer p.wg.Done()
	log.Printf("[Worker-%d] Started", id)

	for {
		select {
		case <-ctx.Done():
			// Context cancelled - shutdown signal
			log.Printf("[Worker-%d] Stopping (context cancelled)", id)
			return

		case job, ok := <-p.queue.Jobs():
			if !ok {
				// Channel closed - shutdown signal
				log.Printf("[Worker-%d] Stopping (channel closed)", id)
				return
			}

			// Process the job
			log.Printf("[Worker-%d] Processing job %s (type: %s)", id, job.ID, job.Type)
			job.SetProcessing()
			p.queue.UpdateJob(job)

			if err := p.processor(ctx, job); err != nil {
				job.SetError(err.Error())
				log.Printf("[Worker-%d] Job %s failed: %v", id, job.ID, err)
			} else {
				log.Printf("[Worker-%d] Job %s completed", id, job.ID)
			}

			p.queue.UpdateJob(job)
		}
	}
}

// Shutdown gracefully stops all workers.
// 1. Closes the job queue (stops accepting new jobs)
// 2. Waits for all workers to finish current jobs
//
// This is the key WaitGroup pattern - waiting for multiple goroutines to complete.
func (p *Pool) Shutdown(ctx context.Context) {
	log.Println("[WorkerPool] Shutting down...")

	// Close the queue to signal workers to stop
	p.queue.Close()

	// Wait for all workers to finish with timeout
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		log.Println("[WorkerPool] All workers stopped")
	case <-ctx.Done():
		log.Println("[WorkerPool] Shutdown timeout - some workers may still be running")
	}
}

// WorkerCount returns the number of workers in the pool.
func (p *Pool) WorkerCount() int {
	return p.numWorkers
}

// QueueLength returns the current number of jobs in the queue.
func (p *Pool) QueueLength() int {
	return p.queue.Len()
}
