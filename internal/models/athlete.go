package models

import (
	"net/http"
	"strings"

	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
)

const (
	GenderMan   = "man"
	GenderWoman = "woman"
)

type Athlete struct {
	AppModel
	WaID        *string      `json:"wa_id" gorm:"unique"` // World Athletics id, the key of imports; NULL for athletes added by hand
	FirstName   *string      `json:"first_name"`
	LastName    *string      `json:"last_name"`
	Country     *string      `json:"country"`
	Gender      string       `json:"gender" gorm:"not null"` // "man" or "woman"
	Disciplines []Discipline `json:"disciplines" gorm:"many2many:athletes_disciplines;constraint:OnDelete:CASCADE"`
}

func (m Athlete) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}
	db = db.Preload("Disciplines")

	queryParams := r.URL.Query()

	if queryParams.Has("search") {
		// expressions match the trigram indexes on athletes
		searchTerm := "%" + queryParams.Get("search") + "%"
		db = db.Where("first_name || ' ' || last_name ILIKE ? OR last_name || ' ' || first_name ILIKE ?", searchTerm, searchTerm)
	}

	disciplineIds, err := httpio.IntListQueryValue(r, "discipline_ids")
	if err != nil {
		return nil, err
	}
	if disciplineIds != nil {
		withDisciplines := newQuery(db).Table("athletes_disciplines").Select("athlete_id").Where("discipline_id IN ?", disciplineIds)
		db = db.Where("athletes.id IN (?)", withDisciplines)
	}

	if queryParams.Has("country") {
		db = db.Where("country = ?", strings.ToUpper(queryParams.Get("country")))
	}

	if queryParams.Has("gender") {
		db = db.Where("gender = ?", strings.ToLower(queryParams.Get("gender")))
	}

	return db, nil
}

func (m Athlete) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	return GetByIdQuery(db.Preload("Disciplines"), r)
}

type AthleteResponse struct {
	ID          uint     `json:"id"`
	FirstName   *string  `json:"first_name"`
	LastName    *string  `json:"last_name"`
	Gender      string   `json:"gender"`
	Country     *string  `json:"country"`
	Disciplines []string `json:"disciplines"`
}

func (m Athlete) BuildResponse() any {
	disciplines := make([]string, len(m.Disciplines))
	for i, discipline := range m.Disciplines {
		disciplines[i] = discipline.Name
	}
	athleteResponse := AthleteResponse{
		ID:          m.ID,
		FirstName:   m.FirstName,
		LastName:    m.LastName,
		Gender:      m.Gender,
		Country:     m.Country,
		Disciplines: disciplines,
	}

	return athleteResponse
}
