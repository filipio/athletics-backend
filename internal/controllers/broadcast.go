package controllers

import (
	"errors"
	"net/http"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetCalendarEvent returns a meeting (by id or slug) with its broadcasts
func GetCalendarEvent(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		byStart := func(db *gorm.DB) *gorm.DB { return db.Order("broadcasts.starts_at, broadcasts.id") }

		event, err := find[models.CalendarEvent](deps.DB.Preload("Broadcasts", byStart), r)
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, event.BuildDetailsResponse())
	}
}

// CreateBroadcast adds a broadcast to the meeting from the path
func CreateBroadcast(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[BroadcastInput](r, deps.DB)
		if err != nil {
			return err
		}

		event, err := find[models.CalendarEvent](deps.DB, r)
		if err != nil {
			return err
		}

		broadcast := models.Broadcast{CalendarEventID: event.ID}
		input.Apply(&broadcast)
		if err := deps.DB.Omit(clause.Associations).Create(&broadcast).Error; err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, broadcast.BuildResponse())
	}
}

// GetVenueBySlug returns a venue with its description
func GetVenueBySlug(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		var venue models.Venue
		err := models.VenueBySlug(deps.DB, r.PathValue("slug")).First(&venue).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpio.RecordNotFoundError{}
		}
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, venue.BuildResponse())
	}
}
