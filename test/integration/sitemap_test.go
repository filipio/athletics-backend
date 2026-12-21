package controllers

import (
	"net/http"
	"testing"
	"time"

	"github.com/filipio/athletics-backend/internal/controllers"
	"github.com/filipio/athletics-backend/internal/models"
)

func TestSitemap(t *testing.T) {
	t.Run("empty sitemap has empty lists", func(t *testing.T) {
		cleanTables(&models.News{}, &models.Broadcast{}, &models.CalendarEvent{}, &models.Venue{})

		response, sitemap, err := executeHttpAnonymous[map[string]any]("GET", "/api/v1/sitemap", nil)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.StatusCode)
		}
		for _, key := range []string{"news", "calendar", "venues"} {
			if entries, ok := (*sitemap)[key].([]any); !ok || len(entries) != 0 {
				t.Errorf("%s: expected an empty list, got %v", key, (*sitemap)[key])
			}
		}
	})

	t.Run("anyone gets slugs of published posts, meetings and venues", func(t *testing.T) {
		cleanTables(&models.News{}, &models.Broadcast{}, &models.CalendarEvent{}, &models.Venue{})
		older := createNews(t, "Starszy wpis", true)
		createNews(t, "Szkic", false)
		createNews(t, "Nowszy wpis", true)
		createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))
		createCalendarEvent(t, calendarPayload("HMP", "2027-02-20"))
		venue := createVenue(t, venuePayload("Stadion Śląski", "Chorzów"))

		for _, token := range []string{"", userToken(t), editorToken(t)} {
			response, sitemap, err := executeHttpWithToken[controllers.SitemapResponse]("GET", "/api/v1/sitemap", nil, token)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK {
				t.Fatalf("expected 200, got %d", response.StatusCode)
			}

			// drafts are left out, also for editors
			if len(sitemap.News) != 2 || sitemap.News[0].Slug != "nowszy-wpis" || sitemap.News[1].Slug != "starszy-wpis" {
				t.Fatalf("unexpected news entries: %+v", sitemap.News)
			}
			if !sitemap.News[1].UpdatedAt.Truncate(time.Microsecond).Equal(older.UpdatedAt.Truncate(time.Microsecond)) {
				t.Errorf("expected updated_at %v, got %v", older.UpdatedAt, sitemap.News[1].UpdatedAt)
			}
			if len(sitemap.Calendar) != 2 || sitemap.Calendar[0].Slug != "memorial-2027" || sitemap.Calendar[1].Slug != "hmp-2027" || sitemap.Calendar[0].UpdatedAt.IsZero() {
				t.Fatalf("unexpected calendar entries: %+v", sitemap.Calendar)
			}
			if len(sitemap.Venues) != 1 || sitemap.Venues[0].Slug != "stadion-slaski" || !sitemap.Venues[0].UpdatedAt.Truncate(time.Microsecond).Equal(venue.UpdatedAt.Truncate(time.Microsecond)) {
				t.Fatalf("unexpected venue entries: %+v", sitemap.Venues)
			}
		}
	})
}
