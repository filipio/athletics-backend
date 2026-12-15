package controllers

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

// the body the web app sends (BroadcastInput in types/broadcasts.ts)
func broadcastPayload(channel, startsAt string) httpio.AnyMap {
	return httpio.AnyMap{"channel": channel, "starts_at": startsAt, "ends_at": nil, "url": nil, "note": nil}
}

func createBroadcast(t *testing.T, eventID any, payload httpio.AnyMap) map[string]any {
	t.Helper()
	response, created, err := Post[map[string]any](fmt.Sprintf("/api/v1/calendar/%v/broadcasts", eventID), payload)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("failed to create broadcast %v: %v %v", payload, err, created)
	}
	return *created
}

func broadcastChannels(t *testing.T, query string) []string {
	t.Helper()
	response, result, err := executeHttpAnonymous[map[string]any]("GET", "/api/v1/broadcasts"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /broadcasts%s: expected 200, got %d: %v", query, response.StatusCode, *result)
	}

	channels := []string{}
	for _, broadcast := range (*result)["data"].([]any) {
		channels = append(channels, broadcast.(map[string]any)["channel"].(string))
	}
	return channels
}

func TestBroadcasts(t *testing.T) {
	t.Run("editor adds, updates and deletes broadcasts of a meeting", func(t *testing.T) {
		cleanTables(&models.Broadcast{}, &models.CalendarEvent{})
		token := editorToken(t)
		event := createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))
		eventPath := fmt.Sprintf("/api/v1/calendar/%v", event["id"])

		payload := broadcastPayload("TVP Sport", "2027-08-22T18:00:00+02:00")
		payload["ends_at"] = "2027-08-22T20:30:00+02:00"
		payload["url"] = "https://sport.tvp.pl"
		payload["note"] = "tylko sesja wieczorna"
		payload["calendar_event_id"] = 999999 // ignored, taken from the path
		response, created, err := executeHttpWithToken[map[string]any]("POST", eventPath+"/broadcasts", payload, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || (*created)["calendar_event_id"] != event["id"] || (*created)["channel"] != "TVP Sport" ||
			(*created)["starts_at"] != "2027-08-22T16:00:00Z" || (*created)["url"] != "https://sport.tvp.pl" || (*created)["note"] != "tylko sesja wieczorna" {
			t.Fatalf("unexpected created broadcast %d: %v", response.StatusCode, *created)
		}
		createBroadcast(t, event["id"], broadcastPayload("Eurosport 1", "2027-08-22T15:00:00+02:00"))

		// the meeting comes with its broadcasts, by start time
		_, details, err := executeHttpAnonymous[map[string]any]("GET", eventPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		broadcasts := (*details)["broadcasts"].([]any)
		if len(broadcasts) != 2 || broadcasts[0].(map[string]any)["channel"] != "Eurosport 1" || broadcasts[1].(map[string]any)["channel"] != "TVP Sport" {
			t.Fatalf("unexpected broadcasts of the meeting: %v", broadcasts)
		}

		// the list has the basic data of the meeting
		_, list, _ := executeHttpAnonymous[map[string]any]("GET", "/api/v1/broadcasts", nil)
		first := (*list)["data"].([]any)[0].(map[string]any)
		meeting := first["event"].(map[string]any)
		if first["channel"] != "Eurosport 1" || meeting["id"] != event["id"] || meeting["slug"] != "memorial-2027" ||
			meeting["name"] != "Memoriał" || meeting["location"] != "Chorzów" {
			t.Fatalf("unexpected list item: %v", first)
		}

		path := fmt.Sprintf("/api/v1/broadcasts/%v", (*created)["id"])
		response, updated, err := executeHttpWithToken[map[string]any]("PUT", path, broadcastPayload("TVP 1", "2027-08-22T19:00:00+02:00"), token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || (*updated)["channel"] != "TVP 1" || (*updated)["ends_at"] != nil ||
			(*updated)["note"] != nil || (*updated)["calendar_event_id"] != event["id"] {
			t.Fatalf("unexpected update result %d: %v", response.StatusCode, *updated)
		}

		expectStatus(t, "DELETE", path, nil, token, http.StatusOK)
		expectStatus(t, "PUT", path, broadcastPayload("TVP 1", "2027-08-22T19:00:00+02:00"), token, http.StatusNotFound)

		// broadcasts go away with their meeting
		expectStatus(t, "DELETE", eventPath, nil, token, http.StatusOK)
		if channels := broadcastChannels(t, ""); len(channels) != 0 {
			t.Fatalf("expected no broadcasts, got %v", channels)
		}
	})

	t.Run("a meeting without broadcasts has an empty list", func(t *testing.T) {
		cleanTables(&models.Broadcast{}, &models.CalendarEvent{})
		event := createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))

		_, details, err := executeHttpAnonymous[map[string]any]("GET", fmt.Sprintf("/api/v1/calendar/%v", event["slug"]), nil)
		if err != nil {
			t.Fatal(err)
		}
		if broadcasts, ok := (*details)["broadcasts"].([]any); !ok || len(broadcasts) != 0 {
			t.Fatalf("expected an empty list of broadcasts, got %v", (*details)["broadcasts"])
		}

		// lists of meetings don't carry broadcasts
		_, list, _ := executeHttpAnonymous[map[string]any]("GET", "/api/v1/calendar", nil)
		if _, has := (*list)["data"].([]any)[0].(map[string]any)["broadcasts"]; has {
			t.Fatal("calendar list items must not contain broadcasts")
		}
	})

	t.Run("anyone can list broadcasts by Polish calendar dates", func(t *testing.T) {
		cleanTables(&models.Broadcast{}, &models.CalendarEvent{})
		event := createCalendarEvent(t, calendarPayload("HMŚ", "2027-03-19"))
		other := createCalendarEvent(t, calendarPayload("Mityng", "2027-03-20"))

		createBroadcast(t, event["id"], broadcastPayload("late", "2027-03-20T22:30:00Z"))  // 23:30 in Poland
		createBroadcast(t, event["id"], broadcastPayload("night", "2027-03-20T23:30:00Z")) // already the 21st in Poland
		createBroadcast(t, other["id"], broadcastPayload("morning", "2027-03-20T09:00:00+01:00"))
		createBroadcast(t, event["id"], broadcastPayload("friday", "2027-03-19T18:00:00+01:00"))

		for query, expected := range map[string][]string{
			"":                               {"friday", "morning", "late", "night"},
			"?from=2027-03-20&to=2027-03-20": {"morning", "late"},
			"?from=2027-03-21":               {"night"},
			"?to=2027-03-19":                 {"friday"},
			"?from=2027-03-20T22:00:00Z":     {"late", "night"},
			"?to=2027-03-20T08:00:00Z":       {"friday", "morning"},
			fmt.Sprintf("?calendar_event_id=%v", other["id"]): {"morning"},
		} {
			if channels := broadcastChannels(t, query); fmt.Sprint(channels) != fmt.Sprint(expected) {
				t.Errorf("GET /broadcasts%s: expected %v, got %v", query, expected, channels)
			}
		}

		expectStatus(t, "GET", "/api/v1/broadcasts?from=tomorrow", nil, "", http.StatusBadRequest)
	})

	t.Run("permissions", func(t *testing.T) {
		cleanTables(&models.Broadcast{}, &models.CalendarEvent{})
		event := createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))
		broadcast := createBroadcast(t, event["id"], broadcastPayload("TVP Sport", "2027-08-22T18:00:00+02:00"))
		createPath := fmt.Sprintf("/api/v1/calendar/%v/broadcasts", event["id"])
		path := fmt.Sprintf("/api/v1/broadcasts/%v", broadcast["id"])
		payload := broadcastPayload("TVP Sport", "2027-08-22T18:00:00+02:00")

		for _, token := range []string{"", userToken(t), organizerToken(t)} {
			expectStatus(t, "GET", "/api/v1/broadcasts", nil, token, http.StatusOK)

			expectStatus(t, "POST", createPath, payload, token, http.StatusUnauthorized)
			expectStatus(t, "PUT", path, payload, token, http.StatusUnauthorized)
			expectStatus(t, "DELETE", path, nil, token, http.StatusUnauthorized)
		}

		for _, token := range []string{editorToken(t), adminToken} {
			expectStatus(t, "POST", createPath, payload, token, http.StatusOK)
			expectStatus(t, "PUT", path, payload, token, http.StatusOK)
		}
		expectStatus(t, "DELETE", path, nil, adminToken, http.StatusOK)
	})

	t.Run("validation errors", func(t *testing.T) {
		cleanTables(&models.Broadcast{}, &models.CalendarEvent{})
		event := createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))
		createPath := fmt.Sprintf("/api/v1/calendar/%v/broadcasts", event["id"])

		for _, change := range []httpio.AnyMap{
			{"channel": " "},
			{"starts_at": nil},
			{"starts_at": "22.08.2027 18:00"},
			{"ends_at": "2027-08-22T17:00:00+02:00"}, // before the start
			{"url": "tvp.pl"},
		} {
			payload := broadcastPayload("TVP Sport", "2027-08-22T18:00:00+02:00")
			for key, value := range change {
				payload[key] = value
			}
			response, result, err := Post[httpio.ErrorsResponse](createPath, payload)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadRequest || result.ErrorType != "validation_error" {
				t.Errorf("%v: expected 400 validation_error, got %d %v", change, response.StatusCode, result)
			}
		}

		expectStatus(t, "POST", "/api/v1/calendar/987654321/broadcasts", broadcastPayload("TVP Sport", "2027-08-22T18:00:00+02:00"), adminToken, http.StatusNotFound)
	})
}
