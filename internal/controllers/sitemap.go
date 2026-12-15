package controllers

import (
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

type SitemapEntry struct {
	Slug      string    `json:"slug"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SitemapResponse struct {
	News     []SitemapEntry `json:"news"`
	Calendar []SitemapEntry `json:"calendar"`
	Venues   []SitemapEntry `json:"venues"`
}

// GetSitemap returns the slugs of every public detail page (published posts, meetings, venues)
// with the time of their last change, so the web app can build sitemap.xml with one request.
func GetSitemap(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		response := SitemapResponse{News: []SitemapEntry{}, Calendar: []SitemapEntry{}, Venues: []SitemapEntry{}}

		err := deps.DB.Model(&models.News{}).Where("status = ?", models.NewsStatusPublished).
			Order("published_at DESC, id DESC").Find(&response.News).Error
		if err != nil {
			return err
		}
		if err := deps.DB.Model(&models.CalendarEvent{}).Order("start_date DESC, id DESC").Find(&response.Calendar).Error; err != nil {
			return err
		}
		if err := deps.DB.Model(&models.Venue{}).Order("name, id").Find(&response.Venues).Error; err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, response)
	}
}
