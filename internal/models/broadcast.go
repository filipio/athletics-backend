package models

import (
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
)

// dates in ?from= / ?to= filters of broadcasts are Polish calendar dates
const broadcastsTimeZone = "Europe/Warsaw"

// A TV or online broadcast of a meeting from the calendar
type Broadcast struct {
	AppModel
	CalendarEventID uint           `json:"calendar_event_id" gorm:"not null;index"`
	CalendarEvent   *CalendarEvent `json:"-"`
	Channel         string         `json:"channel" gorm:"not null"`
	StartsAt        time.Time      `json:"starts_at" gorm:"not null;index"`
	EndsAt          *time.Time     `json:"ends_at"`
	URL             *string        `json:"url"`
	Note            *string        `json:"note"`
}

// supports ?from= and ?to= (YYYY-MM-DD in Polish time or RFC3339, inclusive) on starts_at and ?calendar_event_id=
func (m Broadcast) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}
	db = db.Preload("CalendarEvent")

	if from, _, ok, err := instantQueryValue(r, "from"); err != nil {
		return nil, err
	} else if ok {
		db = db.Where("broadcasts.starts_at >= ?", from)
	}

	if to, dateOnly, ok, err := instantQueryValue(r, "to"); err != nil {
		return nil, err
	} else if ok && dateOnly {
		db = db.Where("broadcasts.starts_at < ?", to.AddDate(0, 0, 1)) // whole day
	} else if ok {
		db = db.Where("broadcasts.starts_at <= ?", to)
	}

	if r.URL.Query().Get("calendar_event_id") != "" {
		db = db.Where("broadcasts.calendar_event_id = ?", httpio.IntQueryValue(r, "calendar_event_id"))
	}

	return db, nil
}

func (m Broadcast) BuildResponse() any {
	return m
}

type BroadcastEvent struct {
	ID       uint   `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

// BroadcastWithEvent is a broadcast with the basic data of its meeting, used in lists
type BroadcastWithEvent struct {
	Broadcast
	Event BroadcastEvent `json:"event"`
}

func (m Broadcast) BuildListItem() any {
	item := BroadcastWithEvent{Broadcast: m}
	if event := m.CalendarEvent; event != nil {
		item.Event = BroadcastEvent{ID: event.ID, Slug: event.Slug, Name: event.Name, Location: event.Location}
	}
	return item
}

// instantQueryValue parses a RFC3339 datetime or a date, which means midnight in Poland
func instantQueryValue(r *http.Request, key string) (value time.Time, dateOnly bool, ok bool, err error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return time.Time{}, false, false, nil
	}

	if value, err := time.Parse(time.RFC3339, raw); err == nil {
		return value, false, true, nil
	}

	location, err := time.LoadLocation(broadcastsTimeZone)
	if err != nil {
		return time.Time{}, false, false, err
	}
	if value, err := time.ParseInLocation(time.DateOnly, raw, location); err == nil {
		return value, true, true, nil
	}

	return time.Time{}, false, false, httpio.AppValidationError{
		FieldPath: key,
		AppError:  httpio.AppError{Message: "must be a date (YYYY-MM-DD) or RFC3339 datetime"},
	}
}
