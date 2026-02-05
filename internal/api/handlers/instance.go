package handlers

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/minha/ec2-idp/internal/api/middleware"
	"github.com/minha/ec2-idp/internal/api/response"
	"github.com/minha/ec2-idp/internal/models"
	"github.com/minha/ec2-idp/internal/repository"
)

// InstanceHandler handles sync read operations for instances
type InstanceHandler struct {
	repo repository.InstanceRepository
}

func NewInstanceHandler(repo repository.InstanceRepository) *InstanceHandler {
	return &InstanceHandler{repo: repo}
}

// List handles GET /api/v1/instances
func (h *InstanceHandler) List(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		response.Unauthorized(w)
		return
	}

	instances, err := h.repo.List(r.Context(), user.ID)
	if err != nil {
		response.InternalError(w)
		return
	}

	if instances == nil {
		instances = []*models.Instance{}
	}

	response.Success(w, map[string]interface{}{
		"instances": instances,
		"count":     len(instances),
	})
}

// Get handles GET /api/v1/instances/{id}
func (h *InstanceHandler) Get(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUser(r.Context())
	if user == nil {
		response.Unauthorized(w)
		return
	}

	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		response.BadRequest(w, "Invalid instance ID")
		return
	}

	instance, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrInstanceNotFound) {
			response.NotFound(w, "Instance not found")
			return
		}
		response.InternalError(w)
		return
	}

	// Verify user owns this instance
	if instance.UserID != user.ID {
		response.NotFound(w, "Instance not found")
		return
	}

	response.Success(w, instance)
}
