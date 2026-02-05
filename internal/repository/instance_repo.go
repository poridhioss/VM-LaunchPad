package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minha/ec2-idp/internal/models"
)

var ErrInstanceNotFound = errors.New("instance not found")

type instanceRepository struct {
	pool *pgxpool.Pool
}

func NewInstanceRepository(pool *pgxpool.Pool) InstanceRepository {
	return &instanceRepository{pool: pool}
}

func (r *instanceRepository) Create(ctx context.Context, instance *models.Instance) error {
	query := `
		INSERT INTO instances (id, user_id, aws_instance_id, instance_type, name, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		RETURNING created_at, updated_at`

	if instance.ID == uuid.Nil {
		instance.ID = uuid.New()
	}
	if instance.Status == "" {
		instance.Status = models.StatusPending
	}

	return r.pool.QueryRow(ctx, query,
		instance.ID,
		instance.UserID,
		instance.AWSInstanceID,
		instance.InstanceType,
		instance.Name,
		instance.Status,
	).Scan(&instance.CreatedAt, &instance.UpdatedAt)
}

func (r *instanceRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Instance, error) {
	query := `
		SELECT id, user_id, aws_instance_id, instance_type, name, status, created_at, updated_at
		FROM instances
		WHERE id = $1`

	instance := &models.Instance{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&instance.ID,
		&instance.UserID,
		&instance.AWSInstanceID,
		&instance.InstanceType,
		&instance.Name,
		&instance.Status,
		&instance.CreatedAt,
		&instance.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInstanceNotFound
		}
		return nil, err
	}
	return instance, nil
}

func (r *instanceRepository) List(ctx context.Context, userID uuid.UUID) ([]*models.Instance, error) {
	query := `
		SELECT id, user_id, aws_instance_id, instance_type, name, status, created_at, updated_at
		FROM instances
		WHERE user_id = $1 AND status != $2
		ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, query, userID, models.StatusTerminated)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var instances []*models.Instance
	for rows.Next() {
		instance := &models.Instance{}
		err := rows.Scan(
			&instance.ID,
			&instance.UserID,
			&instance.AWSInstanceID,
			&instance.InstanceType,
			&instance.Name,
			&instance.Status,
			&instance.CreatedAt,
			&instance.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		instances = append(instances, instance)
	}
	return instances, rows.Err()
}

func (r *instanceRepository) Update(ctx context.Context, instance *models.Instance) error {
	query := `
		UPDATE instances
		SET aws_instance_id = $2, instance_type = $3, name = $4, status = $5, updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at`

	err := r.pool.QueryRow(ctx, query,
		instance.ID,
		instance.AWSInstanceID,
		instance.InstanceType,
		instance.Name,
		instance.Status,
	).Scan(&instance.UpdatedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInstanceNotFound
		}
		return err
	}
	return nil
}

func (r *instanceRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM instances WHERE id = $1`
	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrInstanceNotFound
	}
	return nil
}

func (r *instanceRepository) CountByUser(ctx context.Context, userID uuid.UUID) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM instances
		WHERE user_id = $1 AND status NOT IN ($2, $3)`

	var count int
	err := r.pool.QueryRow(ctx, query, userID, models.StatusTerminated, models.StatusPending).Scan(&count)
	return count, err
}

func (r *instanceRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status models.InstanceStatus) error {
	query := `
		UPDATE instances
		SET status = $2, updated_at = NOW()
		WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, id, status)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrInstanceNotFound
	}
	return nil
}
