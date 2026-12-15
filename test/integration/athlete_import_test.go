package controllers

import (
	"net/http"
	"testing"

	"github.com/filipio/athletics-backend/internal/controllers"
	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

const importPath = "/api/v1/admin/athletes/import"

func importRow(waID, firstName, lastName string, disciplines ...string) httpio.AnyMap {
	return httpio.AnyMap{"wa_id": waID, "first_name": firstName, "last_name": lastName, "country": "pol", "gender": "F", "disciplines": disciplines}
}

func athleteByWaID(t *testing.T, waID string) models.Athlete {
	t.Helper()
	var athlete models.Athlete
	if err := dbInstance.Preload("Disciplines").Where("wa_id = ?", waID).First(&athlete).Error; err != nil {
		t.Fatalf("athlete %s not found: %v", waID, err)
	}
	return athlete
}

func TestAthleteImport(t *testing.T) {
	setup := func() {
		cleanTables(&models.Answer{}, &models.Athlete{}, &models.Discipline{})
		dbInstance.Create(&[]models.Discipline{{Name: "100m", Type: "sprint"}, {Name: "200m", Type: "sprint"}, {Name: "Long Jump", Type: "jump"}})
	}

	t.Run("admin imports athletes, a second import updates them by wa_id", func(t *testing.T) {
		setup()
		manual := "Ręczny"
		dbInstance.Create(&models.Athlete{FirstName: &manual, LastName: &manual, Gender: models.GenderMan}) // no wa_id, untouched

		response, result, err := Post[controllers.AthleteImportResponse](importPath, []httpio.AnyMap{
			importRow("14535586", "Ewa", "Swoboda", "100m", "200m"),
			{"wa_id": "14412345", "first_name": " Jakub ", "last_name": "Szymański", "country": "POL", "gender": "M", "disciplines": []string{}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || result.Created != 2 || result.Updated != 0 || result.Skipped != 0 || len(result.Errors) != 0 {
			t.Fatalf("unexpected import result %d: %+v", response.StatusCode, result)
		}

		swoboda := athleteByWaID(t, "14535586")
		if *swoboda.FirstName != "Ewa" || *swoboda.Country != "POL" || swoboda.Gender != "woman" || len(swoboda.Disciplines) != 2 {
			t.Fatalf("unexpected imported athlete: %+v", swoboda)
		}
		if szymanski := athleteByWaID(t, "14412345"); *szymanski.FirstName != "Jakub" || szymanski.Gender != "man" || len(szymanski.Disciplines) != 0 {
			t.Fatalf("unexpected imported athlete: %+v", szymanski)
		}

		// same wa_id: the athlete keeps the id, data and disciplines are replaced; the body can be wrapped in an object
		response, result, err = Post[controllers.AthleteImportResponse](importPath, httpio.AnyMap{"athletes": []httpio.AnyMap{
			importRow("14535586", "Ewa", "Swoboda-Nowak", "long jump"),
			importRow("14999999", "Pia", "Skrzyszowska", "100m"),
		}})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || result.Created != 1 || result.Updated != 1 || result.Skipped != 0 {
			t.Fatalf("unexpected import result %d: %+v", response.StatusCode, result)
		}
		updated := athleteByWaID(t, "14535586")
		if updated.ID != swoboda.ID || *updated.LastName != "Swoboda-Nowak" || len(updated.Disciplines) != 1 || updated.Disciplines[0].Name != "Long Jump" {
			t.Fatalf("unexpected updated athlete: %+v", updated)
		}

		var total int64
		dbInstance.Model(&models.Athlete{}).Count(&total)
		if total != 4 {
			t.Fatalf("expected 4 athletes (1 manual + 3 imported), got %d", total)
		}

		// imported athletes are served by the existing endpoint in its unchanged shape
		_, list, err := Get[httpio.PaginatedResponse]("/api/v1/athletes?search=Skrzyszowska")
		if err != nil {
			t.Fatal(err)
		}
		athletes := list.Data.([]any)
		if len(athletes) != 1 {
			t.Fatalf("expected 1 athlete, got %v", athletes)
		}
		athlete := athletes[0].(map[string]any)
		if _, has := athlete["birthday"]; has || athlete["gender"] != "woman" || athlete["country"] != "POL" || athlete["disciplines"].([]any)[0] != "100m" {
			t.Fatalf("unexpected athlete response: %v", athlete)
		}
	})

	t.Run("an athlete without wa_id is adopted on an exact, unambiguous match", func(t *testing.T) {
		setup()
		create := func(firstName, lastName, country, gender string) models.Athlete {
			athlete := models.Athlete{FirstName: &firstName, LastName: &lastName, Country: &country, Gender: gender}
			dbInstance.Create(&athlete)
			return athlete
		}
		swoboda := create("ewa", "SWOBODA", "POL", models.GenderWoman) // case differs only
		create("Jan", "Kowalski", "POL", models.GenderMan)             // two of them: ambiguous
		create("Jan", "Kowalski", "POL", models.GenderMan)
		create("Anna", "Nowak", "CZE", models.GenderWoman) // another country

		response, result, err := Post[controllers.AthleteImportResponse](importPath, []httpio.AnyMap{
			importRow("10", "Ewa", "Swoboda", "100m"),
			{"wa_id": "11", "first_name": "Jan", "last_name": "Kowalski", "country": "POL", "gender": "M"},
			importRow("12", "Anna", "Nowak"),
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || result.Created != 2 || result.Updated != 1 || result.Skipped != 0 {
			t.Fatalf("unexpected import result %d: %+v", response.StatusCode, result)
		}
		if adopted := athleteByWaID(t, "10"); adopted.ID != swoboda.ID || *adopted.LastName != "Swoboda" || len(adopted.Disciplines) != 1 {
			t.Fatalf("expected athlete %d to be adopted, got %+v", swoboda.ID, adopted)
		}

		var total int64
		dbInstance.Model(&models.Athlete{}).Count(&total)
		if total != 6 {
			t.Fatalf("expected 6 athletes (4 existing + 2 created), got %d", total)
		}

		// the next import finds the adopted athlete by wa_id, whatever the name
		_, result, _ = Post[controllers.AthleteImportResponse](importPath, []httpio.AnyMap{importRow("10", "Ewa", "Swoboda-Nowak")})
		if result.Updated != 1 || athleteByWaID(t, "10").ID != swoboda.ID {
			t.Fatalf("unexpected second import: %+v", result)
		}
	})

	t.Run("invalid rows are skipped and reported, valid rows are imported", func(t *testing.T) {
		setup()

		response, result, err := Post[controllers.AthleteImportResponse](importPath, []httpio.AnyMap{
			importRow("1", "Ewa", "Swoboda", "100m"),
			importRow("", "Bez", "Identyfikatora"),
			importRow("2", "Anna", "Nieznana", "Quidditch"),
			{"wa_id": "3", "first_name": "Jan", "last_name": "Kowalski", "country": "POL", "gender": "X"},
			{"wa_id": "4", "country": "POL", "gender": "M"},
			{"wa_id": "5", "first_name": "Jan", "last_name": "Bezkraju", "gender": "M"},
			importRow("1", "Ewa", "Powtórzona"),
		})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || result.Created != 1 || result.Updated != 0 || result.Skipped != 6 || len(result.Errors) != 6 {
			t.Fatalf("unexpected import result %d: %+v", response.StatusCode, result)
		}
		expected := []controllers.AthleteImportError{
			{Index: 1, WaID: "", Error: "wa_id is required"},
			{Index: 2, WaID: "2", Error: "unknown discipline: Quidditch"},
			{Index: 3, WaID: "3", Error: "gender must be M or F"},
			{Index: 4, WaID: "4", Error: "first_name or last_name is required"},
			{Index: 5, WaID: "5", Error: "country is required"},
			{Index: 6, WaID: "1", Error: "wa_id is repeated in the request"},
		}
		for i, rowError := range result.Errors {
			if rowError != expected[i] {
				t.Errorf("error %d: expected %+v, got %+v", i, expected[i], rowError)
			}
		}

		var total int64
		dbInstance.Model(&models.Athlete{}).Count(&total)
		if total != 1 || *athleteByWaID(t, "1").LastName != "Swoboda" {
			t.Fatalf("expected only the first row to be imported, got %d athletes", total)
		}
	})

	t.Run("only admins can import", func(t *testing.T) {
		rows := []httpio.AnyMap{importRow("77", "Ewa", "Swoboda")}
		for _, token := range []string{"", userToken(t), organizerToken(t), editorToken(t)} {
			expectStatus(t, "POST", importPath, rows, token, http.StatusUnauthorized)
		}

		var count int64
		dbInstance.Model(&models.Athlete{}).Where("wa_id = ?", "77").Count(&count)
		if count != 0 {
			t.Fatal("athlete imported without permission")
		}
	})

	t.Run("invalid bodies", func(t *testing.T) {
		for _, body := range []any{
			"athletes",
			httpio.AnyMap{"rows": []any{}},
			httpio.AnyMap{"athletes": "all"},
			[]httpio.AnyMap{{"wa_id": 14535586}}, // must be a string
			[]httpio.AnyMap{{"wa_id": "1", "disciplines": "100m"}},
		} {
			response, result, err := Post[httpio.ErrorsResponse](importPath, body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadRequest || result.ErrorType != "validation_error" {
				t.Errorf("%v: expected 400 validation_error, got %d %v", body, response.StatusCode, result)
			}
		}

		// an empty list is fine
		response, result, err := Post[controllers.AthleteImportResponse](importPath, []any{})
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || result.Created != 0 || result.Errors == nil {
			t.Fatalf("unexpected result for an empty import %d: %+v", response.StatusCode, result)
		}
	})
}
