package models

import (
	"time"
)

const PendingRegistrationExpiration = 24 * time.Hour

type PendingRegistration struct {
	AppModel
	Email                 string    `json:"email" gorm:"not null;index"`
	Username              string    `json:"username" gorm:"not null"`
	PasswordHash          string    `json:"-" gorm:"not null"`
	VerificationTokenHash string    `json:"-" gorm:"not null;uniqueIndex"` // sha256 of the token sent by email
	ExpiresAt             time.Time `json:"expires_at" gorm:"not null;index"`
}

// GenerateVerificationToken sets the token hash and expiry, and returns the plain token to send by email
func (pr *PendingRegistration) GenerateVerificationToken() string {
	token := NewSecretToken()
	pr.VerificationTokenHash = HashSecretToken(token)
	pr.ExpiresAt = time.Now().Add(PendingRegistrationExpiration)
	return token
}

func (pr PendingRegistration) IsExpired() bool {
	return time.Now().After(pr.ExpiresAt)
}
