package controllers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func createDiscipline(t *testing.T, name, disciplineType string) models.DisciplineResponse {
	t.Helper()
	response, created, err := Post[models.DisciplineResponse]("/api/v1/disciplines", httpio.AnyMap{"name": name, "type": disciplineType})
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("failed to create discipline %s: %v", name, err)
	}
	return *created
}

func TestDisciplines(t *testing.T) {
	setup := func() {
		cleanTables(&models.Answer{}, &models.Athlete{}, &models.Discipline{})
	}

	t.Run("admin creates, updates and deletes a discipline", func(t *testing.T) {
		setup()

		response, created, err := Post[models.DisciplineResponse]("/api/v1/disciplines", httpio.AnyMap{"name": " skok o tyczce ", "type": "jump", "id": 999999})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || created.ID == 999999 || created.Name != "skok o tyczce" || created.Type != "jump" {
			t.Fatalf("unexpected created discipline %d: %+v", response.StatusCode, created)
		}

		path := fmt.Sprintf("/api/v1/disciplines/%d", created.ID)
		response, updated, err := Put[models.DisciplineResponse](path, httpio.AnyMap{"name": "skok wzwyż", "type": "jump"})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || updated.ID != created.ID || updated.Name != "skok wzwyż" {
			t.Fatalf("unexpected update result %d: %+v", response.StatusCode, updated)
		}

		// keeping its own name is not a duplicate
		expectStatus(t, "PUT", path, httpio.AnyMap{"name": "skok wzwyż", "type": "jump"}, adminToken, http.StatusOK)

		response, found, err := Get[models.DisciplineResponse](path)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || found.Name != "skok wzwyż" || found.Type != "jump" {
			t.Fatalf("unexpected discipline %d: %+v", response.StatusCode, found)
		}

		expectStatus(t, "DELETE", path, nil, adminToken, http.StatusOK)
		expectStatus(t, "GET", path, nil, adminToken, http.StatusNotFound)
	})

	t.Run("validation errors", func(t *testing.T) {
		setup()
		existing := createDiscipline(t, "100m", "sprint")
		other := createDiscipline(t, "200m", "sprint")

		for _, payload := range []httpio.AnyMap{
			{"type": "sprint"},
			{"name": "  ", "type": "sprint"},
			{"name": "400m"},
			{"name": "400m", "type": " "},
			{"name": "100m", "type": "sprint"},
			{"name": " 100M ", "type": "sprint"},
		} {
			response, result, err := Post[httpio.ErrorsResponse]("/api/v1/disciplines", payload)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadRequest || result.ErrorType != "validation_error" {
				t.Errorf("%v: expected 400 validation_error, got %d %v", payload, response.StatusCode, result)
			}
		}

		response, result, err := Put[map[string]any](fmt.Sprintf("/api/v1/disciplines/%d", other.ID), httpio.AnyMap{"name": "100m", "type": "sprint"})
		if err != nil {
			t.Fatal(err)
		}
		details := (*result)["details"].([]any)[0].(map[string]any)
		if response.StatusCode != http.StatusBadRequest || details["details"] != "discipline already exists" || details["path"].([]any)[0] != "name" {
			t.Fatalf("expected duplicate name error, got %d %v", response.StatusCode, *result)
		}

		var count int64
		dbInstance.Model(&models.Discipline{}).Where("name = ?", "100m").Count(&count)
		if count != 1 {
			t.Fatalf("expected one 100m discipline (id %d), got %d", existing.ID, count)
		}
	})

	t.Run("names differing only in case are duplicates", func(t *testing.T) {
		setup()
		createDiscipline(t, "Skok w dal", "jump")
		other := createDiscipline(t, "trójskok", "jump")

		for _, request := range []struct{ method, path string }{
			{"POST", "/api/v1/disciplines"},
			{"PUT", fmt.Sprintf("/api/v1/disciplines/%d", other.ID)},
		} {
			response, result, err := executeHttp[map[string]any](request.method, request.path, httpio.AnyMap{"name": "SKOK W DAL", "type": "jump"})
			if err != nil {
				t.Fatal(err)
			}
			details := (*result)["details"].([]any)[0].(map[string]any)
			if response.StatusCode != http.StatusBadRequest || details["details"] != "discipline already exists" {
				t.Errorf("%s: expected duplicate name error, got %d %v", request.method, response.StatusCode, *result)
			}
		}

		err := dbInstance.Exec("INSERT INTO disciplines (name, type, created_at, updated_at) VALUES ('skok W DAL', 'jump', now(), now())").Error
		if err == nil || !strings.Contains(err.Error(), "idx_disciplines_lower_name") || !strings.Contains(err.Error(), "23505") {
			t.Fatalf("expected unique violation on idx_disciplines_lower_name, got %v", err)
		}
	})

	t.Run("a duplicate saved concurrently is a validation error", func(t *testing.T) {
		setup()
		other := createDiscipline(t, "rzut dyskiem", "throw")

		for _, request := range []struct{ method, path, blockedQuery string }{
			{"POST", "/api/v1/disciplines", `INSERT INTO "disciplines"%`},
			{"PUT", fmt.Sprintf("/api/v1/disciplines/%d", other.ID), `UPDATE "disciplines"%`},
		} {
			dbInstance.Exec("DELETE FROM disciplines WHERE lower(name) = 'rzut młotem'")

			// the uncommitted row is invisible to the BeforeSave check, so the request only hits the unique index
			tx := dbInstance.Begin()
			if err := tx.Exec("INSERT INTO disciplines (name, type, created_at, updated_at) VALUES ('Rzut młotem', 'throw', now(), now())").Error; err != nil {
				tx.Rollback()
				t.Fatal(err)
			}

			type result struct {
				response *http.Response
				body     *map[string]any
				err      error
			}
			done := make(chan result, 1)
			go func() {
				response, body, err := executeHttp[map[string]any](request.method, request.path, httpio.AnyMap{"name": "rzut młotem", "type": "throw"})
				done <- result{response, body, err}
			}()

			deadline := time.Now().Add(5 * time.Second)
			for {
				var waiting int64
				dbInstance.Raw("SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE ?", request.blockedQuery).Scan(&waiting)
				if waiting > 0 {
					break
				}
				if time.Now().After(deadline) {
					tx.Rollback()
					t.Fatalf("%s: request never waited on the unique index", request.method)
				}
				time.Sleep(20 * time.Millisecond)
			}
			if err := tx.Commit().Error; err != nil {
				t.Fatal(err)
			}

			got := <-done
			if got.err != nil {
				t.Fatal(got.err)
			}
			if got.response.StatusCode != http.StatusBadRequest {
				t.Fatalf("%s: expected 400, got %d %v", request.method, got.response.StatusCode, *got.body)
			}
			details := (*got.body)["details"].([]any)[0].(map[string]any)
			if (*got.body)["error_type"] != "validation_error" || details["details"] != "discipline already exists" || details["path"].([]any)[0] != "name" {
				t.Fatalf("%s: expected duplicate name error, got %v", request.method, *got.body)
			}
		}
	})

	t.Run("unknown ids", func(t *testing.T) {
		payload := httpio.AnyMap{"name": "maraton", "type": "road"}
		expectStatus(t, "PUT", "/api/v1/disciplines/987654321", payload, adminToken, http.StatusNotFound)
		expectStatus(t, "DELETE", "/api/v1/disciplines/987654321", nil, adminToken, http.StatusNotFound)
	})

	t.Run("a discipline assigned to athletes can't be deleted", func(t *testing.T) {
		setup()
		response, _, err := Post[any](importPath, []httpio.AnyMap{importRow("14535586", "Ewa", "Swoboda")})
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("failed to import athlete: %v", err)
		}
		discipline := createDiscipline(t, "100m", "sprint")
		athlete := athleteByWaID(t, "14535586")
		dbInstance.Exec("INSERT INTO athletes_disciplines (discipline_id, athlete_id) VALUES (?, ?)", discipline.ID, athlete.ID)

		path := fmt.Sprintf("/api/v1/disciplines/%d", discipline.ID)
		response, result, err := Delete[map[string]any](path)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusBadRequest || (*result)["error_type"] != "validation_error" {
			t.Fatalf("expected 400 validation_error, got %d %v", response.StatusCode, *result)
		}

		if athlete := athleteByWaID(t, "14535586"); len(athlete.Disciplines) != 1 || athlete.Disciplines[0].ID != discipline.ID {
			t.Fatalf("athlete link must be kept, got %+v", athlete.Disciplines)
		}
		expectStatus(t, "GET", path, nil, adminToken, http.StatusOK)
	})

	t.Run("permissions", func(t *testing.T) {
		setup()
		discipline := createDiscipline(t, "skok o tyczce", "jump")
		path := fmt.Sprintf("/api/v1/disciplines/%d", discipline.ID)
		payload := httpio.AnyMap{"name": "trójskok", "type": "jump"}

		for _, token := range []string{"", userToken(t), editorToken(t), organizerToken(t)} {
			expectStatus(t, "POST", "/api/v1/disciplines", payload, token, http.StatusUnauthorized)
			expectStatus(t, "PUT", path, payload, token, http.StatusUnauthorized)
			expectStatus(t, "DELETE", path, nil, token, http.StatusUnauthorized)
		}

		expectStatus(t, "GET", path, nil, userToken(t), http.StatusOK)
		response, found, err := Get[models.DisciplineResponse](path)
		if err != nil || response.StatusCode != http.StatusOK || found.Name != "skok o tyczce" {
			t.Fatalf("discipline must be unchanged, got %d %+v", response.StatusCode, found)
		}
	})
}
