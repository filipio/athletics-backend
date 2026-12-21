package middleware

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

type AuthMiddleware struct {
	deps *config.Dependencies
}

func NewAuthMiddleware(deps *config.Dependencies) *AuthMiddleware {
	return &AuthMiddleware{deps: deps}
}

// admins pass every role check
func (a *AuthMiddleware) AdminOnly(next httpio.HandlerWithError) httpio.HandlerWithError {
	return a.authMiddleware(next, httpio.AdminRole)
}

func (a *AuthMiddleware) Authenticated(next httpio.HandlerWithError) httpio.HandlerWithError {
	return a.authMiddleware(next, "")
}

func (a *AuthMiddleware) UserOnly(next httpio.HandlerWithError) httpio.HandlerWithError {
	return a.authMiddleware(next, httpio.UserRole)
}

func (a *AuthMiddleware) OrganizerOnly(next httpio.HandlerWithError) httpio.HandlerWithError {
	return a.authMiddleware(next, httpio.OrganizerRole)
}

func (a *AuthMiddleware) EditorOnly(next httpio.HandlerWithError) httpio.HandlerWithError {
	return a.authMiddleware(next, httpio.EditorRole)
}

type accessClaims struct {
	SessionID string
	UserID    uint
}

func (a *AuthMiddleware) authMiddleware(next httpio.HandlerWithError, requiredRole string) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		tokenString, err := extractToken(r)
		if err != nil {
			return err
		}

		claims, err := parseToken(tokenString)
		if err != nil {
			return err
		}

		// the session is revoked on logout, which invalidates its access tokens too
		var session models.RefreshToken
		err = a.deps.DB.Where("session_id = ? AND revoked_at IS NULL AND expires_at > ?", claims.SessionID, time.Now()).
			First(&session).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpio.SessionExpiredError{}
		}
		if err != nil {
			return err
		}

		var user models.User
		err = a.deps.DB.Preload("Roles").First(&user, session.UserID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || user.ID != claims.UserID {
			return httpio.UserNotFoundError{}
		}
		if err != nil {
			return err
		}

		// roles come from the database, so role changes apply immediately
		if requiredRole != "" && !user.HasRole(httpio.AdminRole) && !user.HasRole(requiredRole) {
			return httpio.ActionForbiddenError{}
		}

		ctx := context.WithValue(r.Context(), httpio.UserContextKey, user)
		ctx = context.WithValue(ctx, httpio.SessionIDContextKey, claims.SessionID)

		return next(w, r.WithContext(ctx))
	}
}

func extractToken(r *http.Request) (string, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return "", httpio.AuthHeaderMissingError{}
	}

	scheme, token, found := strings.Cut(authHeader, " ")
	if !found || !strings.EqualFold(scheme, "bearer") || token == "" {
		return "", httpio.InvalidAuthHeaderError{}
	}

	return token, nil
}

func parseToken(tokenString string) (*accessClaims, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(tokenString, claims, func(*jwt.Token) (any, error) {
		return []byte(os.Getenv("JWT_SIGNING_SECRET")), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())

	if errors.Is(err, jwt.ErrTokenExpired) {
		return nil, httpio.JwtTokenExpiredError{}
	}
	if err != nil {
		return nil, httpio.JwtTokenParsingError{AppError: httpio.AppError{Message: err.Error()}}
	}
	sessionID, _ := claims["session_id"].(string)
	userID, _ := claims["sub"].(float64)
	if sessionID == "" || userID <= 0 {
		return nil, httpio.InvalidJwtClaimsError{}
	}

	return &accessClaims{SessionID: sessionID, UserID: uint(userID)}, nil
}
