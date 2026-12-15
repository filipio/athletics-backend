package models

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type AnswerOfQuestion struct {
	datatypes.JSON
}

var answerTypes = map[string]func() any{
	"athlete":         func() any { return &AthleteAnswer{} },
	"athletes_three":  func() any { return &AthletesThreeAnswer{} },
	"country":         func() any { return &CountryAnswer{} },
	"countries_three": func() any { return &CountriesThreeAnswer{} },
	"numeric_value":   func() any { return &NumericValueAnswer{} },
}

type AthleteAnswer struct {
	AthleteId uint `json:"athlete_id" validate:"required,id_of=athlete"`
}

type AthletesThreeAnswer struct {
	AthleteIdOne   uint `json:"athlete_id_one" validate:"required,id_of=athlete"`
	AthleteIdTwo   uint `json:"athlete_id_two" validate:"required,id_of=athlete"`
	AthleteIdThree uint `json:"athlete_id_three" validate:"required,id_of=athlete"`
}

type CountryAnswer struct {
	Country string `json:"country" validate:"required"`
}

type CountriesThreeAnswer struct {
	CountryOne   string `json:"country_one" validate:"required"`
	CountryTwo   string `json:"country_two" validate:"required"`
	CountryThree string `json:"country_three" validate:"required"`
}

type NumericValueAnswer struct {
	Value *float64 `json:"value" validate:"required,gte=0"` // pointer so 0 is a valid answer
}

// Normalize validates the answer against the question type and strips unknown keys,
// so answers can be compared with the correct answer.
func (a *AnswerOfQuestion) Normalize(questionType string) error {
	constructor, ok := answerTypes[questionType]
	if !ok {
		return errors.New("invalid question type: " + questionType)
	}

	answer := constructor()
	if err := json.Unmarshal(a.JSON, answer); err != nil {
		return errors.New("invalid json")
	}
	if err := httpio.Validate(answer); err != nil {
		return errors.New("invalid json")
	}

	normalized, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	a.JSON = normalized

	return nil
}

type Answer struct {
	AppModel
	UserID          uint             `json:"user_id" gorm:"not null"`
	QuestionID      uint             `json:"question_id" gorm:"not null"`
	Content         AnswerOfQuestion `json:"content" gorm:"not null"`
	Points          uint             `json:"points" gorm:"not null;default:0"`
	PointsGrantedAt *time.Time       `json:"points_granted_at"`
}

// users see their own answers; answers of others become visible once the event is closed
func (m Answer) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}
	db = visibleAnswers(db, r)

	questionIds, err := httpio.IntListQueryValue(r, "question_ids")
	if err != nil {
		return nil, err
	}
	if questionIds != nil {
		db = db.Where("answers.question_id IN ?", questionIds)
	}

	queryParams := r.URL.Query()
	if queryParams.Has("user_id") {
		db = db.Where("answers.user_id = ?", httpio.IntQueryValue(r, "user_id"))
	}
	if queryParams.Has("event_id") {
		db = db.Where("answers.question_id IN (?)", questionsOfEvent(db, httpio.IntQueryValue(r, "event_id")))
	}

	return db, nil
}

func (m Answer) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	return GetByIdQuery(visibleAnswers(db, r), r)
}

func (m Answer) BuildResponse() any {
	return m
}

func visibleAnswers(db *gorm.DB, r *http.Request) *gorm.DB {
	user, _ := currentUser(r)

	if onlyForCurrentUser(r) {
		return db.Where("answers.user_id = ?", user.ID)
	}
	if isOrganizerOrAdmin(r) {
		return db
	}

	closedQuestions := newQuery(db).Table("questions").
		Select("questions.id").
		Joins("JOIN typer_events ON typer_events.id = questions.event_id").
		Where("typer_events.deadline < NOW()")

	return db.Where("answers.user_id = ? OR answers.question_id IN (?)", user.ID, closedQuestions)
}

func questionsOfEvent(db *gorm.DB, eventID int) *gorm.DB {
	return newQuery(db).Table("questions").Select("id").Where("event_id = ?", eventID)
}

// newQuery returns a fresh query builder (no conditions inherited from db), used for subqueries
func newQuery(db *gorm.DB) *gorm.DB {
	return db.Session(&gorm.Session{NewDB: true})
}
