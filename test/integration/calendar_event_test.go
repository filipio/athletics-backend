package controllers

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func TestCalendarEvents(t *testing.T) {
	t.Run("admin creates, updates and deletes calendar event", func(t *testing.T) {
		cleanTables(&models.CalendarEvent{})

		date := time.Date(2027, 6, 1, 18, 0, 0, 0, time.UTC)
		response, created, err := Post[models.CalendarEvent]("/api/v1/calendar-events", httpio.AnyMap{
			"title":       "Diamond League Oslo",
			"date":        date,
			"description": "Bislett Games",
			"id":          999999, // ignored, not part of the input
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.StatusCode)
		}
		if created.ID == 999999 || created.Title != "Diamond League Oslo" || !created.Date.Equal(date) {
			t.Fatalf("unexpected created event: %+v", created)
		}

		response, updated, err := Put[models.CalendarEvent](fmt.Sprintf("/api/v1/calendar-events/%d", created.ID), httpio.AnyMap{
			"title": "Bislett Games",
			"date":  date,
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || updated.Title != "Bislett Games" || updated.Description != nil {
			t.Fatalf("unexpected update result %d: %+v", response.StatusCode, updated)
		}

		response, _, err = Delete[map[string]any](fmt.Sprintf("/api/v1/calendar-events/%d", created.ID))
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.StatusCode)
		}

		response, _, _ = Get[httpio.ErrorsResponse](fmt.Sprintf("/api/v1/calendar-events/%d", created.ID))
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 after delete, got %d", response.StatusCode)
		}
	})

	t.Run("anyone can list calendar events filtered by date", func(t *testing.T) {
		cleanTables(&models.CalendarEvent{})
		for _, day := range []int{1, 15, 30} {
			dbInstance.Create(&models.CalendarEvent{Title: fmt.Sprintf("day %d", day), Date: time.Date(2027, 6, day, 12, 0, 0, 0, time.UTC)})
		}

		response, result, err := executeHttpAnonymous[httpio.PaginatedResponse]("GET", "/api/v1/calendar-events?from=2027-06-10&to=2027-06-30&order_by=date&order_dir=desc", nil)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.StatusCode)
		}

		events := result.Data.([]any)
		if len(events) != 2 || events[0].(map[string]any)["title"] != "day 30" {
			t.Fatalf("expected days 30 and 15, got %v", events)
		}
	})

	t.Run("anonymous user can't create calendar event", func(t *testing.T) {
		response, _, err := executeHttpAnonymous[httpio.ErrorsResponse]("POST", "/api/v1/calendar-events", httpio.AnyMap{"title": "x", "date": time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", response.StatusCode)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		response, _, err := Post[httpio.ErrorsResponse]("/api/v1/calendar-events", httpio.AnyMap{"description": "no title"})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", response.StatusCode)
		}

		response, _, _ = executeHttpAnonymous[httpio.ErrorsResponse]("GET", "/api/v1/calendar-events?from=yesterday", nil)
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid date, got %d", response.StatusCode)
		}
	})
}

func TestPagination(t *testing.T) {
	t.Run("order_by must be a column", func(t *testing.T) {
		for _, params := range []url.Values{
			{"order_by": {"(SELECT 1)"}},
			{"order_by": {"id;DROP TABLE users"}},
			{"order_by": {"password"}},
			{"order_by": {"id"}, "order_dir": {"desc, id"}},
		} {
			query := params.Encode()
			response, result, err := Get[httpio.ErrorsResponse]("/api/v1/users?" + query)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadRequest || result.ErrorType != "validation_error" {
				t.Errorf("%s: expected 400 validation_error, got %d %v", query, response.StatusCode, result)
			}
		}
	})

	t.Run("order_by accepts json and column names", func(t *testing.T) {
		for _, query := range []string{"order_by=created_at&order_dir=desc", "order_by=CreatedAt"} {
			response, _, err := Get[httpio.PaginatedResponse]("/api/v1/users?" + query)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK {
				t.Errorf("%s: expected 200, got %d", query, response.StatusCode)
			}
		}
	})
}
