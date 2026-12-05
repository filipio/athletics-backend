package controllers

import (
	"errors"
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/internal/email"
	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RequestVerificationPayload struct {
	Email    string `json:"email" validate:"required,email"`
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required,min=8"`
}

func (RequestVerificationPayload) Validate(*gorm.DB) error { return nil }

type VerifyEmailPayload struct {
	Token string `json:"token" validate:"required"`
}

func (VerifyEmailPayload) Validate(*gorm.DB) error { return nil }

func RequestVerification(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		db := deps.DB
		payload, err := httpio.DecodeAndValidate[RequestVerificationPayload](r, db)
		if err != nil {
			return err
		}

		if taken, err := emailTaken(db, payload.Email, 0); err != nil {
			return err
		} else if taken {
			return httpio.EmailAlreadyExistsError{}
		}

		var rateLimit models.EmailVerificationRateLimit
		if err := db.FirstOrCreate(&rateLimit, models.EmailVerificationRateLimit{Email: payload.Email}).Error; err != nil {
			return err
		}

		if !rateLimit.CanRequestVerification() {
			var blockedUntil *string
			if rateLimit.BlockedUntil != nil {
				formatted := rateLimit.BlockedUntil.Format(time.RFC3339)
				blockedUntil = &formatted
			}
			return httpio.EmailVerificationRateLimitError{BlockedUntil: blockedUntil}
		}

		passwordHash, err := models.HashPassword(payload.Password)
		if err != nil {
			return err
		}

		pendingReg := models.PendingRegistration{
			Email:        payload.Email,
			Username:     payload.Username,
			PasswordHash: passwordHash,
		}
		token := pendingReg.GenerateVerificationToken()

		err = db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("email = ?", payload.Email).Delete(&models.PendingRegistration{}).Error; err != nil {
				return err
			}
			if err := tx.Create(&pendingReg).Error; err != nil {
				return err
			}

			rateLimit.IncrementRequestCount()
			return tx.Save(&rateLimit).Error
		})
		if err != nil {
			return err
		}

		err = deps.EmailSender.SendVerificationEmail(r.Context(), email.VerificationEmailParams{
			To:                payload.Email,
			VerificationToken: token,
		})
		if err != nil {
			return httpio.EmailSendError{OriginalError: err}
		}

		return httpio.Encode(w, r, http.StatusOK, httpio.AnyMap{
			"message": "Verification email sent. Please check your inbox.",
		})
	}
}

// VerifyEmail creates the user from a pending registration and logs them in
func VerifyEmail(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		payload, err := httpio.DecodeAndValidate[VerifyEmailPayload](r, deps.DB)
		if err != nil {
			return err
		}

		var tokenPair TokenPair
		err = deps.DB.Transaction(func(tx *gorm.DB) error {
			var pendingReg models.PendingRegistration
			err := tx.Where("verification_token_hash = ?", models.HashSecretToken(payload.Token)).First(&pendingReg).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpio.InvalidVerificationTokenError{}
			}
			if err != nil {
				return err
			}

			// RowsAffected guards against the same token being used concurrently
			result := tx.Delete(&pendingReg)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 || pendingReg.IsExpired() {
				return httpio.InvalidVerificationTokenError{}
			}

			if taken, err := emailTaken(tx, pendingReg.Email, 0); err != nil {
				return err
			} else if taken {
				return httpio.EmailAlreadyExistsError{}
			}

			var role models.Role
			if err := tx.Where("name = ?", httpio.UserRole).First(&role).Error; err != nil {
				return err
			}

			user := models.User{
				Email:    pendingReg.Email,
				Username: pendingReg.Username,
				Password: pendingReg.PasswordHash,
				Roles:    []models.Role{role},
			}
			if err := tx.Create(&user).Error; err != nil {
				return err
			}

			if err := tx.Where("email = ?", pendingReg.Email).Delete(&models.EmailVerificationRateLimit{}).Error; err != nil {
				return err
			}

			tokenPair, err = generateTokenPair(tx, user, uuid.NewString())
			return err
		})
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, tokenPair)
	}
}

// emailTaken reports whether another user (other than exceptID) uses the email
func emailTaken(db *gorm.DB, email string, exceptID uint) (bool, error) {
	var count int64
	err := db.Model(&models.User{}).Where("email = ? AND id <> ?", email, exceptID).Count(&count).Error
	return count > 0, err
}
