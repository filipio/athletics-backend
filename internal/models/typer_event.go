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

// An event of the typer game (table "typer_events"); the API still calls it "event".
type TyperEvent struct {
	AppModel
	Name        string     `json:"name" gorm:"not null"`
	Description *string    `json:"description"`
	Deadline    time.Time  `json:"deadline" gorm:"not null"`
	Status      string     `json:"status" gorm:"not null;default:draft"`
	Questions   []Question `json:"questions,omitempty" gorm:"foreignKey:EventID;constraint:OnDelete:CASCADE"`
}

// users only see published events, organizers and admins see drafts too
func (m TyperEvent) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}

	if r.URL.Query().Get("active") == "true" {
		db = db.Where("NOW() < typer_events.deadline")
	}

	if !isOrganizerOrAdmin(r) {
		db = db.Where("typer_events.status = ?", EventStatusPublished)
	}

	return db, nil
}

func (m TyperEvent) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	if !isOrganizerOrAdmin(r) {
		db = db.Where("typer_events.status = ?", EventStatusPublished)
	}

	return GetByIdQuery(db, r)
}

func (m TyperEvent) BuildResponse() any {
	return m
}

func (m TyperEvent) IsClosed() bool {
	return m.Deadline.Before(time.Now())
}
