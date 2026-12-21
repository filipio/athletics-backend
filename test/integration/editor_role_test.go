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

	t.Run("editor without user role can read profile and log out", func(t *testing.T) {
		email := "editor-only@example.com"
		createUserWithRoles(t, email, "some-password", httpio.EditorRole)

		_, login, err := Post[map[string]any]("/api/v1/login", httpio.AnyMap{"email": email, "password": "some-password"})
		if err != nil {
			t.Fatalf("login failed: %v", err)
		}
		accessToken := (*login)["access_token"].(string)
		refreshToken := (*login)["refresh_token"].(string)

		expectStatus(t, "GET", "/api/v1/users/me", nil, accessToken, http.StatusOK)
		expectStatus(t, "POST", "/api/v1/auth/logout", nil, accessToken, http.StatusOK)
		expectStatus(t, "POST", "/api/v1/auth/refresh", httpio.AnyMap{"refresh_token": refreshToken}, "", http.StatusUnauthorized)
		expectStatus(t, "GET", "/api/v1/users/me", nil, accessToken, http.StatusUnauthorized)
	})

	t.Run("profile and logout require a token", func(t *testing.T) {
		expectStatus(t, "GET", "/api/v1/users/me", nil, "", http.StatusUnauthorized)
		expectStatus(t, "POST", "/api/v1/auth/logout", nil, "", http.StatusUnauthorized)
	})

	t.Run("organizer is not an editor", func(t *testing.T) {
		expectStatus(t, "POST", "/api/v1/calendar", calendarPayload("x", "2027-01-01"), organizerToken(t), http.StatusUnauthorized)
	})

	t.Run("editor manages calendar", func(t *testing.T) {
		expectStatus(t, "POST", "/api/v1/calendar", calendarPayload("x", "2027-01-01"), editorToken(t), http.StatusOK)
	})
}
