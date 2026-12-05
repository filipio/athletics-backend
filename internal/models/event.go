package models

import (
	"net/http"
	"time"

	"gorm.io/gorm"
)

const (
	EventStatusDraft     = "draft"
	EventStatusPublished = "published"
)

type Event struct {
	AppModel
	Name        string     `json:"name" gorm:"not null"`
	Description *string    `json:"description"`
	Deadline    time.Time  `json:"deadline" gorm:"not null"`
	Status      string     `json:"status" gorm:"not null;default:draft"`
	Questions   []Question `json:"questions,omitempty" gorm:"foreignKey:EventID;constraint:OnDelete:CASCADE"`
}

// users only see published events, organizers and admins see drafts too
func (m Event) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}

	if r.URL.Query().Get("active") == "true" {
		db = db.Where("NOW() < events.deadline")
	}

	if !isOrganizerOrAdmin(r) {
		db = db.Where("events.status = ?", EventStatusPublished)
	}

	return db, nil
}

func (m Event) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	if !isOrganizerOrAdmin(r) {
		db = db.Where("events.status = ?", EventStatusPublished)
	}

	return GetByIdQuery(db, r)
}

func (m Event) BuildResponse() any {
	return m
}

func (m Event) IsClosed() bool {
	return m.Deadline.Before(time.Now())
}
