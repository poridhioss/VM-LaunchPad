package service

import (
	"context"
	"fmt"
	"math/rand"
	"time"
)

// EC2Client interface for EC2 operations
type EC2Client interface {
	LaunchInstance(ctx context.Context, instanceType, name string) (string, error)
	StartInstance(ctx context.Context, instanceID string) error
	StopInstance(ctx context.Context, instanceID string) error
	TerminateInstance(ctx context.Context, instanceID string) error
}

// MockEC2Client simulates EC2 operations
type MockEC2Client struct {
	// Simulate latency
	minLatency time.Duration
	maxLatency time.Duration
}

func NewMockEC2Client() *MockEC2Client {
	return &MockEC2Client{
		minLatency: 100 * time.Millisecond,
		maxLatency: 500 * time.Millisecond,
	}
}

func (m *MockEC2Client) simulateLatency() {
	latency := m.minLatency + time.Duration(rand.Int63n(int64(m.maxLatency-m.minLatency)))
	time.Sleep(latency)
}

func (m *MockEC2Client) generateInstanceID() string {
	const chars = "0123456789abcdef"
	id := make([]byte, 17)
	for i := range id {
		id[i] = chars[rand.Intn(len(chars))]
	}
	return "i-" + string(id)
}

func (m *MockEC2Client) LaunchInstance(ctx context.Context, instanceType, name string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
	}

	m.simulateLatency()
	instanceID := m.generateInstanceID()
	fmt.Printf("[MockEC2] Launched instance %s (type: %s, name: %s)\n", instanceID, instanceType, name)
	return instanceID, nil
}

func (m *MockEC2Client) StartInstance(ctx context.Context, instanceID string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	m.simulateLatency()
	fmt.Printf("[MockEC2] Started instance %s\n", instanceID)
	return nil
}

func (m *MockEC2Client) StopInstance(ctx context.Context, instanceID string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	m.simulateLatency()
	fmt.Printf("[MockEC2] Stopped instance %s\n", instanceID)
	return nil
}

func (m *MockEC2Client) TerminateInstance(ctx context.Context, instanceID string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	m.simulateLatency()
	fmt.Printf("[MockEC2] Terminated instance %s\n", instanceID)
	return nil
}
