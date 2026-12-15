package controllers

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

// the body the web app sends (CalendarEventInput in types/calendar.ts)
func calendarPayload(name, startDate string) httpio.AnyMap {
	return httpio.AnyMap{
		"name":                    name,
		"start_date":              startDate,
		"end_date":                nil,
		"location":                "Chorzów",
		"country":                 "POL",
		"category":                "meeting",
		"details_url":             nil,
		"results_url":             nil,
		"environment":             "outdoor",
		"tier":                    "diamond_league",
		"lekko_competition_slugs": []string{},
		"medal_note":              nil,
	}
}

func createCalendarEvent(t *testing.T, payload httpio.AnyMap) map[string]any {
	t.Helper()
	response, created, err := Post[map[string]any]("/api/v1/calendar", payload)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("failed to create calendar event %v: %v %v", payload["name"], err, created)
	}
	return *created
}

func calendarNames(t *testing.T, query string) []string {
	t.Helper()
	response, result, err := executeHttpAnonymous[map[string]any]("GET", "/api/v1/calendar"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /calendar%s: expected 200, got %d: %v", query, response.StatusCode, *result)
	}
	if _, paginated := (*result)["pagination_info"]; paginated {
		t.Fatal("the calendar is returned as a whole, without pagination")
	}

	names := []string{}
	for _, event := range (*result)["data"].([]any) {
		names = append(names, event.(map[string]any)["name"].(string))
	}
	return names
}

func TestCalendarEvents(t *testing.T) {
	t.Run("editor creates, updates and deletes calendar event", func(t *testing.T) {
		cleanTables(&models.News{}, &models.CalendarEvent{})
		token := editorToken(t)

		payload := calendarPayload("Memoriał Kamili Skolimowskiej", "2027-08-22")
		payload["end_date"] = "2027-08-23"
		payload["details_url"] = "https://memorialkamili.pl"
		payload["lekko_competition_slugs"] = []string{"memorial-2027-dzien-1", "memorial-2027-dzien-2"}
		payload["medal_note"] = "Diamentowa Liga"
		payload["id"] = 999999    // ignored, not part of the input
		payload["slug"] = "other" // ignored, derived from the name and the year
		response, created, err := executeHttpWithToken[map[string]any]("POST", "/api/v1/calendar", payload, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d: %v", response.StatusCode, *created)
		}
		expected := map[string]any{
			"slug": "memorial-kamili-skolimowskiej-2027", "name": "Memoriał Kamili Skolimowskiej",
			"start_date": "2027-08-22", "end_date": "2027-08-23", "location": "Chorzów", "country": "POL",
			"category": "meeting", "environment": "outdoor", "tier": "diamond_league",
			"details_url": "https://memorialkamili.pl", "results_url": nil, "medal_note": "Diamentowa Liga",
		}
		for key, value := range expected {
			if (*created)[key] != value {
				t.Errorf("%s: expected %v, got %v", key, value, (*created)[key])
			}
		}
		if slugs := (*created)["lekko_competition_slugs"].([]any); len(slugs) != 2 || slugs[0] != "memorial-2027-dzien-1" {
			t.Errorf("unexpected lekko_competition_slugs: %v", slugs)
		}
		id := uint((*created)["id"].(float64))
		if id == 999999 {
			t.Fatal("id taken from the input")
		}

		// full replacement; the slug is the address of the meeting and stays
		path := fmt.Sprintf("/api/v1/calendar/%d", id)
		response, updated, err := executeHttpWithToken[map[string]any]("PUT", path, calendarPayload("Memoriał Skolimowskiej", "2028-08-20"), token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || (*updated)["name"] != "Memoriał Skolimowskiej" || (*updated)["start_date"] != "2028-08-20" ||
			(*updated)["end_date"] != nil || (*updated)["medal_note"] != nil || (*updated)["slug"] != "memorial-kamili-skolimowskiej-2027" {
			t.Fatalf("unexpected update result %d: %v", response.StatusCode, *updated)
		}
		if slugs := (*updated)["lekko_competition_slugs"].([]any); len(slugs) != 0 {
			t.Fatalf("expected an empty list of slugs, got %v", slugs)
		}

		// readable by id and by slug
		for _, key := range []string{fmt.Sprint(id), "memorial-kamili-skolimowskiej-2027"} {
			response, found, err := executeHttpAnonymous[map[string]any]("GET", "/api/v1/calendar/"+key, nil)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK || (*found)["name"] != "Memoriał Skolimowskiej" {
				t.Fatalf("GET /calendar/%s: unexpected result %d: %v", key, response.StatusCode, *found)
			}
		}

		expectStatus(t, "DELETE", path, nil, token, http.StatusOK)
		expectStatus(t, "GET", path, nil, "", http.StatusNotFound)
		expectStatus(t, "GET", "/api/v1/calendar/memorial-kamili-skolimowskiej-2027", nil, "", http.StatusNotFound)
	})

	t.Run("slugs are unique per name and year", func(t *testing.T) {
		cleanTables(&models.News{}, &models.CalendarEvent{})

		slugs := []any{
			createCalendarEvent(t, calendarPayload("Mityng halowy – Łódź", "2027-01-30"))["slug"],
			createCalendarEvent(t, calendarPayload("Mityng halowy – Łódź", "2027-02-10"))["slug"],
			createCalendarEvent(t, calendarPayload("Mityng halowy – Łódź", "2028-01-29"))["slug"],
			createCalendarEvent(t, calendarPayload("???", "2028-01-29"))["slug"],
		}
		expected := []any{"mityng-halowy-lodz-2027", "mityng-halowy-lodz-2027-2", "mityng-halowy-lodz-2028", "zawody-2028"}
		if fmt.Sprint(slugs) != fmt.Sprint(expected) {
			t.Fatalf("expected slugs %v, got %v", expected, slugs)
		}
	})

	t.Run("anyone can list the calendar filtered by dates and classification", func(t *testing.T) {
		cleanTables(&models.News{}, &models.CalendarEvent{})

		indoor := calendarPayload("HMP", "2027-02-20")
		indoor["end_date"] = "2027-02-21"
		indoor["category"] = "championship"
		indoor["environment"] = "indoor"
		indoor["tier"] = "championship"
		createCalendarEvent(t, indoor)
		walk := calendarPayload("Chód", "2027-04-10")
		walk["category"] = "race_walk"
		walk["environment"] = nil
		walk["tier"] = nil
		createCalendarEvent(t, walk)
		createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))
		createCalendarEvent(t, calendarPayload("Mityng styczniowy", "2027-01-30"))

		for query, expected := range map[string][]string{
			"":                                {"Mityng styczniowy", "HMP", "Chód", "Memoriał"}, // ordered by start date, more than a default page would not be cut
			"?from=2027-02-21":                {"HMP", "Chód", "Memoriał"},                      // still running on the 21st
			"?from=2027-02-22":                {"Chód", "Memoriał"},
			"?to=2027-02-20":                  {"Mityng styczniowy", "HMP"},
			"?from=2027-02-01&to=2027-04-10":  {"HMP", "Chód"},
			"?from=2027-04-10T00:00:00Z":      {"Chód", "Memoriał"},
			"?category=race_walk":             {"Chód"},
			"?environment=indoor":             {"HMP"},
			"?tier=diamond_league":            {"Mityng styczniowy", "Memoriał"},
			"?category=meeting&to=2027-06-01": {"Mityng styczniowy"},
			"?per_page=1":                     {"Mityng styczniowy", "HMP", "Chód", "Memoriał"},
		} {
			if names := calendarNames(t, query); fmt.Sprint(names) != fmt.Sprint(expected) {
				t.Errorf("GET /calendar%s: expected %v, got %v", query, expected, names)
			}
		}

		expectStatus(t, "GET", "/api/v1/calendar?from=yesterday", nil, "", http.StatusBadRequest)
		expectStatus(t, "GET", "/api/v1/calendar?to=2027-13-01", nil, "", http.StatusBadRequest)
	})

	t.Run("permissions", func(t *testing.T) {
		cleanTables(&models.News{}, &models.CalendarEvent{})
		event := createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))
		path := fmt.Sprintf("/api/v1/calendar/%v", event["id"])

		for _, token := range []string{"", userToken(t), organizerToken(t)} {
			expectStatus(t, "GET", "/api/v1/calendar", nil, token, http.StatusOK)
			expectStatus(t, "GET", path, nil, token, http.StatusOK)

			expectStatus(t, "POST", "/api/v1/calendar", calendarPayload("x", "2027-01-01"), token, http.StatusUnauthorized)
			expectStatus(t, "PUT", path, calendarPayload("x", "2027-01-01"), token, http.StatusUnauthorized)
			expectStatus(t, "DELETE", path, nil, token, http.StatusUnauthorized)
		}

		for _, token := range []string{editorToken(t), adminToken} {
			expectStatus(t, "PUT", path, calendarPayload("Memoriał", "2027-08-22"), token, http.StatusOK)
		}
		expectStatus(t, "DELETE", path, nil, adminToken, http.StatusOK)
	})

	t.Run("the old /calendar-events routes are gone", func(t *testing.T) {
		expectStatus(t, "GET", "/api/v1/calendar-events", nil, "", http.StatusNotFound)
	})

	t.Run("validation errors", func(t *testing.T) {
		for _, change := range []httpio.AnyMap{
			{"name": ""},
			{"name": "  "},
			{"location": ""},
			{"start_date": ""},
			{"start_date": "22.08.2027"},
			{"start_date": "2027-08-22T10:00:00Z"},
			{"end_date": "2027-08-21"}, // before the start
			{"end_date": "soon"},
			{"category": "marathon"},
			{"environment": "underwater"},
			{"tier": "Diamond League!"},
			{"details_url": "javascript:alert(1)"},
			{"results_url": "not a url"},
			{"lekko_competition_slugs": []string{""}},
			{"lekko_competition_slugs": "abc"},
		} {
			payload := calendarPayload("Memoriał", "2027-08-22")
			for key, value := range change {
				payload[key] = value
			}
			response, result, err := Post[httpio.ErrorsResponse]("/api/v1/calendar", payload)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadRequest || result.ErrorType != "validation_error" {
				t.Errorf("%v: expected 400 validation_error, got %d %v", change, response.StatusCode, result)
			}
		}

		// optional fields can be left out
		response, created, err := Post[map[string]any]("/api/v1/calendar", httpio.AnyMap{"name": "Minimalny", "start_date": "2027-05-01", "location": "Kraków"})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || (*created)["category"] != "other" || (*created)["environment"] != nil ||
			fmt.Sprint((*created)["lekko_competition_slugs"]) != "[]" {
			t.Fatalf("unexpected minimal event %d: %v", response.StatusCode, *created)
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
