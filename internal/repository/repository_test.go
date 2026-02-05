package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minha/ec2-idp/internal/models"
	"github.com/minha/ec2-idp/internal/repository"
)

// getTestPool returns a connection pool for testing
// Requires PostgreSQL to be running
func getTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := "postgres://ec2idp:ec2idp_secret@localhost:5432/ec2idp?sslmode=disable"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("Skipping test: could not connect to database: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("Skipping test: could not ping database: %v", err)
	}

	return pool
}

func TestUserRepository_Create(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	repo := repository.NewUserRepository(pool)
	ctx := context.Background()

	user := &models.User{
		Email:        "test-" + uuid.New().String()[:8] + "@example.com",
		Name:         "Test User",
		APIKey:       "api-key-" + uuid.New().String(),
		MaxInstances: 3,
	}

	err := repo.Create(ctx, user)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}

	if user.ID == uuid.Nil {
		t.Error("Expected user ID to be set")
	}
	if user.CreatedAt.IsZero() {
		t.Error("Expected CreatedAt to be set")
	}

	// Verify we can fetch the user
	fetched, err := repo.GetByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("Failed to get user by ID: %v", err)
	}
	if fetched.Email != user.Email {
		t.Errorf("Expected email %s, got %s", user.Email, fetched.Email)
	}
}

func TestUserRepository_GetByAPIKey(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	repo := repository.NewUserRepository(pool)
	ctx := context.Background()

	// Test with the seeded user
	user, err := repo.GetByAPIKey(ctx, "test-api-key-12345")
	if err != nil {
		t.Fatalf("Failed to get user by API key: %v", err)
	}
	if user.Email != "test@example.com" {
		t.Errorf("Expected email test@example.com, got %s", user.Email)
	}
}

func TestInstanceRepository_CRUD(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	userRepo := repository.NewUserRepository(pool)
	instanceRepo := repository.NewInstanceRepository(pool)
	ctx := context.Background()

	// Get test user
	user, err := userRepo.GetByAPIKey(ctx, "test-api-key-12345")
	if err != nil {
		t.Fatalf("Failed to get test user: %v", err)
	}

	// Create instance
	instance := &models.Instance{
		UserID:        user.ID,
		AWSInstanceID: "i-test" + uuid.New().String()[:8],
		InstanceType:  "t2.micro",
		Name:          "test-instance",
		Status:        models.StatusPending,
	}

	err = instanceRepo.Create(ctx, instance)
	if err != nil {
		t.Fatalf("Failed to create instance: %v", err)
	}

	// Get by ID
	fetched, err := instanceRepo.GetByID(ctx, instance.ID)
	if err != nil {
		t.Fatalf("Failed to get instance: %v", err)
	}
	if fetched.Name != instance.Name {
		t.Errorf("Expected name %s, got %s", instance.Name, fetched.Name)
	}

	// Update status
	err = instanceRepo.UpdateStatus(ctx, instance.ID, models.StatusRunning)
	if err != nil {
		t.Fatalf("Failed to update status: %v", err)
	}

	// Verify update
	fetched, _ = instanceRepo.GetByID(ctx, instance.ID)
	if fetched.Status != models.StatusRunning {
		t.Errorf("Expected status running, got %s", fetched.Status)
	}

	// List instances
	instances, err := instanceRepo.List(ctx, user.ID)
	if err != nil {
		t.Fatalf("Failed to list instances: %v", err)
	}
	if len(instances) == 0 {
		t.Error("Expected at least one instance")
	}

	// Count by user
	count, err := instanceRepo.CountByUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("Failed to count instances: %v", err)
	}
	if count == 0 {
		t.Error("Expected count > 0")
	}

	// Delete (cleanup)
	err = instanceRepo.Delete(ctx, instance.ID)
	if err != nil {
		t.Fatalf("Failed to delete instance: %v", err)
	}
}

func TestInstanceRepository_NotFound(t *testing.T) {
	pool := getTestPool(t)
	defer pool.Close()

	repo := repository.NewInstanceRepository(pool)
	ctx := context.Background()

	_, err := repo.GetByID(ctx, uuid.New())
	if err != repository.ErrInstanceNotFound {
		t.Errorf("Expected ErrInstanceNotFound, got %v", err)
	}
}
