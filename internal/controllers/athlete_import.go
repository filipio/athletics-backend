package controllers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AthleteImportRow struct {
	WaID        string   `json:"wa_id"`
	FirstName   string   `json:"first_name"`
	LastName    string   `json:"last_name"`
	Country     string   `json:"country"`
	Gender      string   `json:"gender"`      // M / F (also man / woman)
	Disciplines []string `json:"disciplines"` // names of existing disciplines
}

type AthleteImportError struct {
	Index int    `json:"index"` // position of the row in the request
	WaID  string `json:"wa_id"`
	Error string `json:"error"`
}

type AthleteImportResponse struct {
	Created int                  `json:"created"`
	Updated int                  `json:"updated"`
	Skipped int                  `json:"skipped"`
	Errors  []AthleteImportError `json:"errors"`
}

var importGenders = map[string]string{"m": models.GenderMan, "man": models.GenderMan, "f": models.GenderWoman, "woman": models.GenderWoman}

// ImportAthletes creates or updates (by wa_id) the athletes from the request.
// The body is a JSON array of athletes, or an object with the array under "athletes".
// Rows are independent: an invalid row is skipped and reported, the others are still imported.
func ImportAthletes(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		rows, err := decodeAthleteImport(r.Body)
		if err != nil {
			return err
		}

		var disciplines []models.Discipline
		if err := deps.DB.Find(&disciplines).Error; err != nil {
			return err
		}
		disciplinesByName := make(map[string]models.Discipline, len(disciplines))
		for _, discipline := range disciplines {
			disciplinesByName[strings.ToLower(discipline.Name)] = discipline
		}

		response := AthleteImportResponse{Errors: []AthleteImportError{}}
		seen := map[string]bool{}
		for index, row := range rows {
			row.WaID = strings.TrimSpace(row.WaID)

			athlete, rowDisciplines, err := buildImportedAthlete(row, disciplinesByName)
			if err == nil && seen[row.WaID] {
				err = errors.New("wa_id is repeated in the request")
			}
			if err != nil {
				response.Skipped++
				response.Errors = append(response.Errors, AthleteImportError{Index: index, WaID: row.WaID, Error: err.Error()})
				continue
			}
			seen[row.WaID] = true

			created, err := upsertAthlete(deps.DB, athlete, rowDisciplines)
			if err != nil {
				return err
			}
			if created {
				response.Created++
			} else {
				response.Updated++
			}
		}

		return httpio.Encode(w, r, http.StatusOK, response)
	}
}

func decodeAthleteImport(body io.Reader) ([]AthleteImportRow, error) {
	invalid := httpio.InvalidJSONError{AppError: httpio.AppError{Message: "request body must be a json array of athletes or an object with the array under \"athletes\""}}

	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, invalid
	}

	var rows []AthleteImportRow
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '[' {
		err = json.Unmarshal(trimmed, &rows)
	} else {
		var wrapped struct {
			Athletes *[]AthleteImportRow `json:"athletes"`
		}
		if err = json.Unmarshal(trimmed, &wrapped); err == nil {
			if wrapped.Athletes == nil {
				return nil, requiredError("athletes")
			}
			rows = *wrapped.Athletes
		}
	}

	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return nil, httpio.AppValidationError{
			FieldPath: typeErr.Field,
			AppError:  httpio.AppError{Message: fmt.Sprintf("must be of type %s", typeErr.Type.String())},
		}
	}
	if err != nil {
		return nil, invalid
	}

	return rows, nil
}

// validates a row; the returned error is the message reported for the row
func buildImportedAthlete(row AthleteImportRow, disciplinesByName map[string]models.Discipline) (models.Athlete, []models.Discipline, error) {
	firstName := strings.TrimSpace(row.FirstName)
	lastName := strings.TrimSpace(row.LastName)
	country := strings.ToUpper(strings.TrimSpace(row.Country))
	gender, genderKnown := importGenders[strings.ToLower(strings.TrimSpace(row.Gender))]

	switch {
	case row.WaID == "":
		return models.Athlete{}, nil, errors.New("wa_id is required")
	case firstName == "" && lastName == "":
		return models.Athlete{}, nil, errors.New("first_name or last_name is required")
	case !genderKnown:
		return models.Athlete{}, nil, errors.New("gender must be M or F")
	case country == "":
		return models.Athlete{}, nil, errors.New("country is required")
	}

	disciplines := make([]models.Discipline, 0, len(row.Disciplines))
	added := map[uint]bool{}
	for _, name := range row.Disciplines {
		discipline, ok := disciplinesByName[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			return models.Athlete{}, nil, fmt.Errorf("unknown discipline: %s", name)
		}
		if !added[discipline.ID] {
			added[discipline.ID] = true
			disciplines = append(disciplines, discipline)
		}
	}

	athlete := models.Athlete{WaID: &row.WaID, FirstName: &firstName, LastName: &lastName, Country: &country, Gender: gender}
	return athlete, disciplines, nil
}

// findImportedAthlete returns the stored athlete with the same wa_id. Athletes added before imports existed
// have no wa_id: one of them is adopted when it is the only one with exactly the same names, country and gender,
// so the import doesn't create a duplicate next to an athlete that typer answers already point to.
func findImportedAthlete(tx *gorm.DB, athlete models.Athlete) (models.Athlete, error) {
	var existing models.Athlete
	err := tx.Where("wa_id = ?", *athlete.WaID).First(&existing).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return existing, err
	}

	var candidates []models.Athlete
	err = tx.Where("wa_id IS NULL AND lower(first_name) = lower(?) AND lower(last_name) = lower(?) AND country = ? AND gender = ?",
		*athlete.FirstName, *athlete.LastName, *athlete.Country, athlete.Gender).Limit(2).Find(&candidates).Error
	if err != nil {
		return existing, err
	}
	if len(candidates) != 1 {
		return existing, gorm.ErrRecordNotFound
	}
	return candidates[0], nil
}

// upsertAthlete returns true when the athlete was created, false when an existing one was updated.
// The id of an existing athlete is kept, so answers of the typer still point to it.
func upsertAthlete(db *gorm.DB, athlete models.Athlete, disciplines []models.Discipline) (bool, error) {
	created := false

	err := db.Transaction(func(tx *gorm.DB) error {
		existing, err := findImportedAthlete(tx, athlete)
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			created = true
			if err := tx.Omit(clause.Associations).Create(&athlete).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			athlete.AppModel = existing.AppModel
			if err := tx.Omit(clause.Associations).Save(&athlete).Error; err != nil {
				return err
			}
		}

		return tx.Model(&athlete).Association("Disciplines").Replace(disciplines)
	})

	return created, err
}
