package controllers

import (
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type LoginPayload struct {
	Email    string `json:"email" validate:"required"`
	Password string `json:"password" validate:"required"`
}

func (LoginPayload) Validate(*gorm.DB) error { return nil }

type RefreshTokenPayload struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

func (RefreshTokenPayload) Validate(*gorm.DB) error { return nil }

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

func Login(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		payload, err := httpio.DecodeAndValidate[LoginPayload](r, deps.DB)
		if err != nil {
			return err
		}

		var user models.User
		err = deps.DB.Where("email = ?", payload.Email).First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpio.LoginError{}
		}
		if err != nil {
			return err
		}

		if !models.CheckPassword(user.Password, payload.Password) {
			return httpio.LoginError{}
		}

		tokenPair, err := generateTokenPair(deps.DB, user, uuid.NewString())
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, tokenPair)
	}
}

// RefreshToken rotates the refresh token: the used one is deleted and a new pair is issued for the same session
func RefreshToken(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		payload, err := httpio.DecodeAndValidate[RefreshTokenPayload](r, deps.DB)
		if err != nil {
			return err
		}

		var tokenPair TokenPair
		err = deps.DB.Transaction(func(tx *gorm.DB) error {
			var token models.RefreshToken
			err := tx.Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", models.HashSecretToken(payload.RefreshToken), time.Now()).
				First(&token).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpio.InvalidRefreshTokenError{}
			}
			if err != nil {
				return err
			}

			// RowsAffected guards against the same token being used concurrently
			result := tx.Delete(&token)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return httpio.InvalidRefreshTokenError{}
			}

			var user models.User
			if err := tx.First(&user, token.UserID).Error; err != nil {
				return httpio.InvalidRefreshTokenError{}
			}

			tokenPair, err = generateTokenPair(tx, user, token.SessionID)
			return err
		})
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, tokenPair)
	}
}

func Logout(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		sessionID, ok := r.Context().Value(httpio.SessionIDContextKey).(string)
		if !ok || sessionID == "" {
			return httpio.SessionExpiredError{}
		}

		err := deps.DB.Model(&models.RefreshToken{}).
			Where("session_id = ?", sessionID).
			Update("revoked_at", time.Now()).Error
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, httpio.AnyMap{"message": "logged out successfully"})
	}
}

// generateTokenPair issues a short-lived access token and stores a long-lived refresh token, both bound to sessionID
// the roles claim is informational for clients; authorization always uses roles from the database
func generateTokenPair(db *gorm.DB, user models.User, sessionID string) (TokenPair, error) {
	var roleNames []string
	if err := db.Model(&models.Role{}).
		Joins("JOIN user_roles ON user_roles.role_id = roles.id").
		Where("user_roles.user_id = ?", user.ID).
		Pluck("roles.name", &roleNames).Error; err != nil {
		return TokenPair{}, err
	}

	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":        user.ID,
		"exp":        time.Now().Add(httpio.AccessTokenExpiration).Unix(),
		"roles":      roleNames,
		"username":   user.Username,
		"session_id": sessionID,
	}).SignedString([]byte(os.Getenv("JWT_SIGNING_SECRET")))
	if err != nil {
		return TokenPair{}, err
	}

	refreshToken := models.NewSecretToken()
	err = db.Create(&models.RefreshToken{
		UserID:    user.ID,
		SessionID: sessionID,
		TokenHash: models.HashSecretToken(refreshToken),
		ExpiresAt: time.Now().Add(httpio.RefreshTokenExpiration),
	}).Error
	if err != nil {
		return TokenPair{}, err
	}

	return TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(httpio.AccessTokenExpiration.Seconds()),
	}, nil
}
