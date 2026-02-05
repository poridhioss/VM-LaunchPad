package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/minha/ec2-idp/internal/api/response"
	"github.com/minha/ec2-idp/internal/models"
	"github.com/minha/ec2-idp/internal/repository"
)

type contextKey string

const UserContextKey contextKey = "user"

// Auth middleware validates API key and injects user into context
func Auth(userRepo repository.UserRepository) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			apiKey := extractAPIKey(r)
			if apiKey == "" {
				response.Unauthorized(w)
				return
			}

			user, err := userRepo.GetByAPIKey(r.Context(), apiKey)
			if err != nil {
				if err == repository.ErrUserNotFound {
					response.Unauthorized(w)
					return
				}
				response.InternalError(w)
				return
			}

			// Add user to context
			ctx := context.WithValue(r.Context(), UserContextKey, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func extractAPIKey(r *http.Request) string {
	// Check Authorization header: "Bearer <api-key>"
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}

	// Check X-API-Key header
	if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
		return apiKey
	}

	return ""
}

// GetUser retrieves the user from context
func GetUser(ctx context.Context) *models.User {
	user, ok := ctx.Value(UserContextKey).(*models.User)
	if !ok {
		return nil
	}
	return user
}
