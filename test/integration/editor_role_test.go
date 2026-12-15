package controllers

import (
	"net/http"
	"testing"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func TestEditorRole(t *testing.T) {
	t.Run("editor role is seeded", func(t *testing.T) {
		var role models.Role
		if err := dbInstance.Where("name = ?", httpio.EditorRole).First(&role).Error; err != nil {
			t.Fatalf("editor role not found: %v", err)
		}
	})

	t.Run("editor can't manage users or typer", func(t *testing.T) {
		token := editorToken(t)

		expectStatus(t, "GET", "/api/v1/users", nil, token, http.StatusUnauthorized)
		expectStatus(t, "POST", "/api/v1/users", httpio.AnyMap{"email": "x@example.com", "username": "x", "password": "some-password"}, token, http.StatusUnauthorized)
		expectStatus(t, "POST", "/api/v1/events", httpio.AnyMap{"name": "x", "deadline": time.Now().Add(time.Hour)}, token, http.StatusUnauthorized)
		expectStatus(t, "POST", "/api/v1/questions", httpio.AnyMap{}, token, http.StatusUnauthorized)

		// reads available to every logged in user still work
		expectStatus(t, "GET", "/api/v1/users/me", nil, token, http.StatusOK)
		expectStatus(t, "GET", "/api/v1/events", nil, token, http.StatusOK)
	})

	t.Run("organizer is not an editor", func(t *testing.T) {
		token := createUserWithRoles(t, "organizer-only@example.com", "organizer-password", httpio.OrganizerRole)

		expectStatus(t, "POST", "/api/v1/calendar-events", httpio.AnyMap{"title": "x", "date": time.Now()}, token, http.StatusUnauthorized)
	})

	t.Run("editor manages calendar", func(t *testing.T) {
		expectStatus(t, "POST", "/api/v1/calendar-events", httpio.AnyMap{"title": "x", "date": time.Now()}, editorToken(t), http.StatusOK)
	})
}
