package controllers

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

// the body the web app sends (VenueInput in types/venues.ts)
func venuePayload(name, city string) httpio.AnyMap {
	return httpio.AnyMap{
		"name":          name,
		"city":          city,
		"description":   "Opis obiektu",
		"photo_url":     nil,
		"photo_author":  nil,
		"photo_licence": nil,
		"lekko_city":    city,
	}
}

func createVenue(t *testing.T, payload httpio.AnyMap) models.Venue {
	t.Helper()
	response, created, err := Post[models.Venue]("/api/v1/venues", payload)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("failed to create venue %v: %v", payload["name"], err)
	}
	return *created
}

func TestVenues(t *testing.T) {
	t.Run("editor creates, updates and deletes a venue", func(t *testing.T) {
		cleanTables(&models.Venue{})
		token := editorToken(t)

		payload := venuePayload("Stadion Śląski", "Chorzów")
		payload["photo_url"] = "https://example.com/slaski.jpg"
		payload["photo_author"] = "Jan Kowalski"
		payload["photo_licence"] = "CC BY-SA 4.0"
		payload["id"] = 999999     // ignored, not part of the input
		payload["slug"] = "kociol" // ignored, derived from the name
		response, created, err := executeHttpWithToken[models.Venue]("POST", "/api/v1/venues", payload, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || created.ID == 999999 || created.Slug != "stadion-slaski" || created.City != "Chorzów" ||
			created.Description != "Opis obiektu" || *created.PhotoLicence != "CC BY-SA 4.0" || *created.LekkoCity != "Chorzów" {
			t.Fatalf("unexpected created venue %d: %+v", response.StatusCode, created)
		}

		// full replacement; the slug is the address of the venue and stays
		path := fmt.Sprintf("/api/v1/venues/%d", created.ID)
		response, updated, err := executeHttpWithToken[models.Venue]("PUT", path, venuePayload("Kocioł Czarownic", "Chorzów"), token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || updated.Name != "Kocioł Czarownic" || updated.Slug != "stadion-slaski" ||
			updated.PhotoURL != nil || updated.PhotoAuthor != nil {
			t.Fatalf("unexpected update result %d: %+v", response.StatusCode, updated)
		}

		response, found, err := executeHttpAnonymous[models.Venue]("GET", "/api/v1/venues/stadion-slaski", nil)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || found.ID != created.ID || found.Description != "Opis obiektu" {
			t.Fatalf("unexpected venue %d: %+v", response.StatusCode, found)
		}

		expectStatus(t, "DELETE", path, nil, token, http.StatusOK)
		expectStatus(t, "GET", "/api/v1/venues/stadion-slaski", nil, "", http.StatusNotFound)
	})

	t.Run("anyone can list venues, without descriptions, by name", func(t *testing.T) {
		cleanTables(&models.Venue{})
		createVenue(t, venuePayload("Stadion Śląski", "Chorzów"))
		createVenue(t, venuePayload("Arena Toruń", "Toruń"))
		second := createVenue(t, venuePayload("Arena Toruń", "Toruń"))
		unnamed := createVenue(t, venuePayload("???", "Łódź"))
		if second.Slug != "arena-torun-2" || unnamed.Slug != "obiekt" {
			t.Fatalf("unexpected slugs: %q, %q", second.Slug, unnamed.Slug)
		}

		response, result, err := executeHttpAnonymous[map[string]any]("GET", "/api/v1/venues?per_page=1", nil)
		if err != nil {
			t.Fatal(err)
		}
		venues := (*result)["data"].([]any)
		if response.StatusCode != http.StatusOK || len(venues) != 4 {
			t.Fatalf("expected all 4 venues, got %d: %v", response.StatusCode, venues)
		}
		first := venues[0].(map[string]any)
		if first["name"] != "???" || venues[1].(map[string]any)["slug"] != "arena-torun" || venues[3].(map[string]any)["name"] != "Stadion Śląski" {
			t.Fatalf("unexpected order: %v", venues)
		}
		if _, hasDescription := first["description"]; hasDescription {
			t.Fatal("list items must not contain description")
		}
		if first["city"] != "Łódź" || first["lekko_city"] != "Łódź" || first["updated_at"] == nil {
			t.Fatalf("unexpected list item: %v", first)
		}
	})

	t.Run("permissions", func(t *testing.T) {
		cleanTables(&models.Venue{})
		venue := createVenue(t, venuePayload("Stadion Śląski", "Chorzów"))
		path := fmt.Sprintf("/api/v1/venues/%d", venue.ID)
		payload := venuePayload("Stadion Śląski", "Chorzów")

		for _, token := range []string{"", userToken(t), organizerToken(t)} {
			expectStatus(t, "GET", "/api/v1/venues", nil, token, http.StatusOK)
			expectStatus(t, "GET", "/api/v1/venues/"+venue.Slug, nil, token, http.StatusOK)

			expectStatus(t, "POST", "/api/v1/venues", payload, token, http.StatusUnauthorized)
			expectStatus(t, "PUT", path, payload, token, http.StatusUnauthorized)
			expectStatus(t, "DELETE", path, nil, token, http.StatusUnauthorized)
		}

		for _, token := range []string{editorToken(t), adminToken} {
			expectStatus(t, "POST", "/api/v1/venues", payload, token, http.StatusOK)
			expectStatus(t, "PUT", path, payload, token, http.StatusOK)
		}
		expectStatus(t, "DELETE", path, nil, adminToken, http.StatusOK)
	})

	t.Run("validation errors", func(t *testing.T) {
		for _, change := range []httpio.AnyMap{{"name": ""}, {"name": "  "}, {"city": ""}, {"description": 5}} {
			payload := venuePayload("Stadion Śląski", "Chorzów")
			for key, value := range change {
				payload[key] = value
			}
			response, result, err := Post[httpio.ErrorsResponse]("/api/v1/venues", payload)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadRequest || result.ErrorType != "validation_error" {
				t.Errorf("%v: expected 400 validation_error, got %d %v", change, response.StatusCode, result)
			}
		}

		expectStatus(t, "PUT", "/api/v1/venues/987654321", venuePayload("x", "y"), adminToken, http.StatusNotFound)
	})
}
