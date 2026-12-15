package controllers

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func TestUsers(t *testing.T) {
	t.Run("seeded admin password is hashed", func(t *testing.T) {
		var admin models.User
		dbInstance.Where("email = ?", adminEmail).First(&admin)
		if !models.IsPasswordHash(admin.Password) {
			t.Fatal("admin password is not hashed")
		}
	})

	t.Run("admin creates user who can log in, then changes password and roles", func(t *testing.T) {
		dbInstance.Where("email = ?", "created@example.com").Delete(&models.User{})

		response, created, err := Post[models.UserResponse]("/api/v1/users", httpio.AnyMap{
			"email":    "created@example.com",
			"username": "created",
			"password": "first-password",
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || len(created.Roles) != 1 || created.Roles[0] != "user" {
			t.Fatalf("unexpected create result %d: %+v", response.StatusCode, created)
		}

		var stored models.User
		dbInstance.First(&stored, created.ID)
		if !models.IsPasswordHash(stored.Password) {
			t.Fatal("password stored without hashing")
		}
		loginAs(t, "created@example.com", "first-password")

		response, updated, err := Put[models.UserResponse](fmt.Sprintf("/api/v1/users/%d", created.ID), httpio.AnyMap{
			"email":    "created@example.com",
			"username": "renamed",
			"password": "second-password",
			"roles":    []string{"user", "organizer"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || updated.Username != "renamed" || len(updated.Roles) != 2 {
			t.Fatalf("unexpected update result %d: %+v", response.StatusCode, updated)
		}
		loginAs(t, "created@example.com", "second-password")

		// password is kept when omitted
		response, _, _ = Put[models.UserResponse](fmt.Sprintf("/api/v1/users/%d", created.ID), httpio.AnyMap{
			"email":    "created@example.com",
			"username": "renamed",
		})
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.StatusCode)
		}
		loginAs(t, "created@example.com", "second-password")
	})

	t.Run("email must be unique", func(t *testing.T) {
		response, result, err := Post[httpio.ErrorsResponse]("/api/v1/users", httpio.AnyMap{
			"email":    adminEmail,
			"username": "duplicate",
			"password": "some-password",
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %v", response.StatusCode, result)
		}
	})

	t.Run("user can't access admin endpoints", func(t *testing.T) {
		token := createUser(t, "plain@example.com", "plain-password")

		response, _, err := executeHttpWithToken[httpio.ErrorsResponse]("GET", "/api/v1/users", nil, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", response.StatusCode)
		}

		response, me, err := executeHttpWithToken[models.UserResponse]("GET", "/api/v1/users/me", nil, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || me.Email != "plain@example.com" {
			t.Fatalf("unexpected /users/me result %d: %+v", response.StatusCode, me)
		}
	})
}

// createUser (re)creates a user with the "user" role and returns an access token
func createUser(t *testing.T, email, password string) string {
	t.Helper()
	return createUserWithRoles(t, email, password)
}

// createUserWithRoles (re)creates a user with the given roles ("user" when empty) and returns an access token
func createUserWithRoles(t *testing.T, email, password string, roles ...string) string {
	t.Helper()
	dbInstance.Where("email = ?", email).Delete(&models.User{})

	payload := httpio.AnyMap{"email": email, "username": email, "password": password}
	if len(roles) > 0 {
		payload["roles"] = roles
	}
	response, _, err := Post[models.UserResponse]("/api/v1/users", payload)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("failed to create user %s: %v", email, err)
	}

	return loginAs(t, email, password)
}

// tokens of users created by tokenFor; logins are rate limited, so they are reused between tests
var cachedTokens = map[string]string{}

// tokenFor returns an access token of a user with the given roles, creating the user on first use.
// Roles are not hierarchical (only admins pass every check), so pass "user" as well where needed.
func tokenFor(t *testing.T, email string, roles ...string) string {
	t.Helper()
	if token, ok := cachedTokens[email]; ok {
		return token
	}
	token := createUserWithRoles(t, email, "some-password", roles...)
	cachedTokens[email] = token
	return token
}

func editorToken(t *testing.T) string {
	t.Helper()
	return tokenFor(t, "editor@example.com", httpio.UserRole, httpio.EditorRole)
}

func userToken(t *testing.T) string {
	t.Helper()
	return tokenFor(t, "plain-user@example.com", httpio.UserRole)
}

func organizerToken(t *testing.T) string {
	t.Helper()
	return tokenFor(t, "organizer@example.com", httpio.UserRole, httpio.OrganizerRole)
}

// expectStatus sends a request with the given token ("" = anonymous) and fails the test on a different status
func expectStatus(t *testing.T, method, path string, body any, token string, expected int) {
	t.Helper()
	response, result, err := executeHttpWithToken[any](method, path, body, token)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	if response.StatusCode != expected {
		t.Fatalf("%s %s: expected %d, got %d: %v", method, path, expected, response.StatusCode, *result)
	}
}
