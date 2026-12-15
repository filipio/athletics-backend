package controllers

import (
	"net/http"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func PublishEvent(deps *config.Dependencies) httpio.HandlerWithError {
	return setEventStatus(deps, models.EventStatusPublished)
}

func UnpublishEvent(deps *config.Dependencies) httpio.HandlerWithError {
	return setEventStatus(deps, models.EventStatusDraft)
}

// idempotent: setting the current status returns the event unchanged
func setEventStatus(deps *config.Dependencies, status string) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		event, err := find[models.TyperEvent](deps.DB, r)
		if err != nil {
			return err
		}

		if event.Status != status {
			event.Status = status
			if err := deps.DB.Model(&event).Update("status", status).Error; err != nil {
				return err
			}
		}

		return httpio.Encode(w, r, http.StatusOK, event.BuildResponse())
	}
}
