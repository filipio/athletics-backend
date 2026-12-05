package models

import (
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
)

type CalendarEvent struct {
	AppModel
	Title       string    `json:"title" gorm:"not null"`
	Date        time.Time `json:"date" gorm:"not null;index"`
	Description *string   `json:"description"`
}

// supports ?from= and ?to= filters (RFC3339 or YYYY-MM-DD, inclusive)
func (m CalendarEvent) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}

	if from, ok, err := timeQueryValue(r, "from"); err != nil {
		return nil, err
	} else if ok {
		db = db.Where("calendar_events.date >= ?", from)
	}

	if to, ok, err := timeQueryValue(r, "to"); err != nil {
		return nil, err
	} else if ok {
		if len(r.URL.Query().Get("to")) == len(time.DateOnly) {
			to = to.AddDate(0, 0, 1).Add(-time.Nanosecond) // whole day
		}
		db = db.Where("calendar_events.date <= ?", to)
	}

	return db, nil
}

func (m CalendarEvent) BuildResponse() any {
	return m
}

func timeQueryValue(r *http.Request, key string) (time.Time, bool, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return time.Time{}, false, nil
	}

	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if value, err := time.Parse(layout, raw); err == nil {
			return value, true, nil
		}
	}

	return time.Time{}, false, httpio.AppValidationError{
		FieldPath: key,
		AppError:  httpio.AppError{Message: "must be a date (YYYY-MM-DD) or RFC3339 datetime"},
	}
}
