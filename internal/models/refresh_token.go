package models

import (
	"time"
)

type RefreshToken struct {
	AppModel
	UserID    uint       `json:"user_id" gorm:"not null;index"`
	TokenHash string     `json:"-" gorm:"not null;uniqueIndex"` // sha256 of the token
	SessionID string     `json:"session_id" gorm:"not null;unique;type:uuid;index"`
	ExpiresAt time.Time  `json:"expires_at" gorm:"not null;index"`
	RevokedAt *time.Time `json:"revoked_at" gorm:"index"`
}
