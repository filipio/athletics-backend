package models

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

const (
	DefaultCalendarCategory   = "other"
	calendarEventSlugFallback = "zawody"
)

// A meeting in the calendar. Dates are calendar dates (no time), a meeting can span several days.
type CalendarEvent struct {
	AppModel
	Slug        string  `json:"slug" gorm:"not null;unique"`
	Name        string  `json:"name" gorm:"not null"`
	StartDate   Date    `json:"start_date" gorm:"not null;index"`
	EndDate     *Date   `json:"end_date"`
	Location    string  `json:"location" gorm:"not null;default:''"`
	Country     *string `json:"country"`
	Category    string  `json:"category" gorm:"not null;default:other"`
	Environment *string `json:"environment"`
	Tier        *string `json:"tier"`
	DetailsURL  *string `json:"details_url"`
	ResultsURL  *string `json:"results_url"`
	// slugs of the matching competitions in lekko.space, another database, so no foreign key
	LekkoCompetitionSlugs pq.StringArray `json:"lekko_competition_slugs" gorm:"type:text[];not null;default:'{}'"`
	MedalNote             *string        `json:"medal_note"`
	Description           *string        `json:"description"` // from the first version of the calendar, not used by the web app
	Broadcasts            []Broadcast    `json:"-" gorm:"constraint:OnDelete:CASCADE"`
}

// supports ?from= and ?to= (YYYY-MM-DD, inclusive; meetings overlapping the range are returned)
// and ?category=, ?environment=, ?tier= filters
func (m CalendarEvent) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}

	if from, ok, err := dateQueryValue(r, "from"); err != nil {
		return nil, err
	} else if ok {
		db = db.Where("COALESCE(calendar_events.end_date, calendar_events.start_date) >= ?", from)
	}

	if to, ok, err := dateQueryValue(r, "to"); err != nil {
		return nil, err
	} else if ok {
		db = db.Where("calendar_events.start_date <= ?", to)
	}

	for _, column := range []string{"category", "environment", "tier"} {
		if value := r.URL.Query().Get(column); value != "" {
			db = db.Where(fmt.Sprintf("calendar_events.%s = ?", column), value)
		}
	}

	return db, nil
}

// {id} can be the numeric id or the slug
func (m CalendarEvent) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	key := r.PathValue("id")
	if _, err := strconv.ParseUint(key, 10, 64); err != nil {
		return db.Where("calendar_events.slug = ?", key)
	}

	return GetByIdQuery(db, r)
}

func (m CalendarEvent) BuildResponse() any {
	if m.LekkoCompetitionSlugs == nil {
		m.LekkoCompetitionSlugs = pq.StringArray{}
	}
	return m
}

// CalendarEventDetails is a meeting with its broadcasts
type CalendarEventDetails struct {
	CalendarEvent
	Broadcasts []Broadcast `json:"broadcasts"`
}

func (m CalendarEvent) BuildDetailsResponse() any {
	broadcasts := m.Broadcasts
	if broadcasts == nil {
		broadcasts = []Broadcast{}
	}
	return CalendarEventDetails{CalendarEvent: m.BuildResponse().(CalendarEvent), Broadcasts: broadcasts}
}

func (m *CalendarEvent) BeforeCreate(tx *gorm.DB) error {
	return m.AssignSlug(tx)
}

// AssignSlug derives the slug from the name and the year of the meeting ("memorial-skolimowskiej-2027").
// The slug is the public address of the meeting, so it is assigned once and kept on updates.
func (m *CalendarEvent) AssignSlug(db *gorm.DB) error {
	if m.Slug != "" {
		return nil
	}

	base := Slugify(m.Name)
	if base == "" {
		base = calendarEventSlugFallback
	}

	slug, err := UniqueSlug(db, &CalendarEvent{}, fmt.Sprintf("%s-%d", base, m.StartDate.Year()), m.ID)
	m.Slug = slug
	return err
}

// dateQueryValue parses a date query param; any time part (RFC3339) is ignored
func dateQueryValue(r *http.Request, key string) (string, bool, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return "", false, nil
	}

	if len(raw) > len(time.DateOnly) {
		if _, err := time.Parse(time.RFC3339, raw); err == nil {
			raw = raw[:len(time.DateOnly)]
		}
	}
	if _, err := time.Parse(time.DateOnly, raw); err != nil {
		return "", false, httpio.AppValidationError{
			FieldPath: key,
			AppError:  httpio.AppError{Message: "must be a date (YYYY-MM-DD)"},
		}
	}

	return raw, true, nil
}
