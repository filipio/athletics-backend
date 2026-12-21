package controllers

import (
	"strings"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Request payloads. Models are never decoded directly from requests,
// so clients can only set the fields listed here.

type EventInput struct {
	Name        string    `json:"name" validate:"required"`
	Description *string   `json:"description"`
	Deadline    time.Time `json:"deadline" validate:"required"`
	Status      string    `json:"status" validate:"omitempty,oneof=draft published"`
}

func (in EventInput) Validate(*gorm.DB) error { return nil }

func (in EventInput) Apply(m *models.TyperEvent) {
	m.Name = in.Name
	m.Description = in.Description
	m.Deadline = in.Deadline
	if in.Status != "" {
		m.Status = in.Status
	}
}

type QuestionInput struct {
	EventID       uint                     `json:"event_id" validate:"required,id_of=typer_event"`
	Content       string                   `json:"content" validate:"required"`
	Type          string                   `json:"type" validate:"required,oneof=athlete athletes_three country countries_three numeric_value"`
	Points        uint                     `json:"points" validate:"required,gte=1"`
	CorrectAnswer *models.AnswerOfQuestion `json:"correct_answer"`
}

func (in *QuestionInput) Validate(*gorm.DB) error {
	if in.CorrectAnswer == nil {
		return nil
	}
	if err := in.CorrectAnswer.Normalize(in.Type); err != nil {
		return httpio.AppValidationError{FieldPath: "correct_answer", AppError: httpio.AppError{Message: err.Error()}}
	}
	return nil
}

func (in *QuestionInput) Apply(m *models.Question) {
	m.EventID = in.EventID
	m.Content = in.Content
	m.Type = in.Type
	m.Points = in.Points
	m.CorrectAnswer = in.CorrectAnswer
}

type CreateAnswerInput struct {
	QuestionID uint                    `json:"question_id" validate:"required,id_of=question"`
	Content    models.AnswerOfQuestion `json:"content" validate:"required"`
}

func (in *CreateAnswerInput) Validate(db *gorm.DB) error {
	return validateAnswer(db, in.QuestionID, &in.Content)
}

type UpdateAnswerInput struct {
	Content models.AnswerOfQuestion `json:"content" validate:"required"`
}

func (in UpdateAnswerInput) Validate(*gorm.DB) error { return nil } // validated against the stored question in UpdateAnswer

// answers can only be given to open questions of published events
func validateAnswer(db *gorm.DB, questionID uint, content *models.AnswerOfQuestion) error {
	var question models.Question
	if err := db.First(&question, questionID).Error; err != nil {
		return err
	}

	var event models.TyperEvent
	if err := db.First(&event, question.EventID).Error; err != nil {
		return err
	}

	if event.Status != models.EventStatusPublished || event.IsClosed() {
		return httpio.AppValidationError{FieldPath: "question_id", AppError: httpio.AppError{Message: "event is already closed"}}
	}

	if err := content.Normalize(question.Type); err != nil {
		return httpio.AppValidationError{FieldPath: "content", AppError: httpio.AppError{Message: err.Error()}}
	}

	return nil
}

type CreateUserInput struct {
	Email    string   `json:"email" validate:"required,email"`
	Username string   `json:"username" validate:"required"`
	Password string   `json:"password" validate:"required,min=8"`
	Roles    []string `json:"roles" validate:"omitempty,dive,oneof=admin user organizer editor"`
}

func (in CreateUserInput) Validate(*gorm.DB) error { return nil }

type UpdateUserInput struct {
	Email    string   `json:"email" validate:"required,email"`
	Username string   `json:"username" validate:"required"`
	Password string   `json:"password" validate:"omitempty,min=8"` // empty keeps the current password
	Roles    []string `json:"roles" validate:"omitempty,dive,oneof=admin user organizer editor"`
}

func (in UpdateUserInput) Validate(*gorm.DB) error { return nil }

type CalendarEventInput struct {
	Name                  string   `json:"name" validate:"required"`
	StartDate             string   `json:"start_date" validate:"required,datetime=2006-01-02"`
	EndDate               *string  `json:"end_date" validate:"omitempty,datetime=2006-01-02"`
	Location              string   `json:"location" validate:"required"`
	Country               *string  `json:"country"`
	Category              string   `json:"category" validate:"omitempty,oneof=championship meeting road cross_country race_walk other"`
	Environment           *string  `json:"environment" validate:"omitempty,oneof=indoor outdoor"`
	Tier                  *string  `json:"tier" validate:"omitempty,max=50,slug_id"` // the list of tiers is not final, so any identifier is accepted
	DetailsURL            *string  `json:"details_url" validate:"omitempty,http_url"`
	ResultsURL            *string  `json:"results_url" validate:"omitempty,http_url"`
	LekkoCompetitionSlugs []string `json:"lekko_competition_slugs" validate:"omitempty,dive,required"`
	MedalNote             *string  `json:"medal_note"`
	Description           *string  `json:"description"` // legacy field: kept when omitted, cleared by an empty string
}

func (in *CalendarEventInput) Validate(*gorm.DB) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Location = strings.TrimSpace(in.Location)
	if in.Name == "" {
		return requiredError("name")
	}
	if in.Location == "" {
		return requiredError("location")
	}

	in.EndDate = emptyToNil(in.EndDate)
	if in.EndDate != nil && *in.EndDate < in.StartDate { // both are YYYY-MM-DD
		return httpio.AppValidationError{FieldPath: "end_date", AppError: httpio.AppError{Message: "must not be before start_date"}}
	}

	in.Country = emptyToNil(in.Country)
	in.Environment = emptyToNil(in.Environment)
	in.Tier = emptyToNil(in.Tier)
	in.DetailsURL = emptyToNil(in.DetailsURL)
	in.ResultsURL = emptyToNil(in.ResultsURL)
	in.MedalNote = emptyToNil(in.MedalNote)
	return nil
}

func (in *CalendarEventInput) Apply(m *models.CalendarEvent) {
	m.Name = in.Name
	m.StartDate, _ = models.ParseDate(in.StartDate) // format checked by the validator
	m.EndDate = nil
	if in.EndDate != nil {
		endDate, _ := models.ParseDate(*in.EndDate)
		m.EndDate = &endDate
	}
	m.Location = in.Location
	m.Country = in.Country
	m.Category = in.Category
	if m.Category == "" {
		m.Category = models.DefaultCalendarCategory
	}
	m.Environment = in.Environment
	m.Tier = in.Tier
	m.DetailsURL = in.DetailsURL
	m.ResultsURL = in.ResultsURL
	m.LekkoCompetitionSlugs = append(pq.StringArray{}, in.LekkoCompetitionSlugs...)
	m.MedalNote = in.MedalNote
	if in.Description != nil {
		m.Description = emptyToNil(in.Description)
	}
}

type BroadcastInput struct {
	Channel  string     `json:"channel" validate:"required"`
	StartsAt time.Time  `json:"starts_at" validate:"required"`
	EndsAt   *time.Time `json:"ends_at"`
	URL      *string    `json:"url" validate:"omitempty,http_url"`
	Note     *string    `json:"note"`
}

func (in *BroadcastInput) Validate(*gorm.DB) error {
	in.Channel = strings.TrimSpace(in.Channel)
	if in.Channel == "" {
		return requiredError("channel")
	}
	if in.EndsAt != nil && in.EndsAt.Before(in.StartsAt) {
		return httpio.AppValidationError{FieldPath: "ends_at", AppError: httpio.AppError{Message: "must not be before starts_at"}}
	}

	in.URL = emptyToNil(in.URL)
	in.Note = emptyToNil(in.Note)
	return nil
}

// the meeting of a broadcast is set on create (from the path) and can't be changed
func (in *BroadcastInput) Apply(m *models.Broadcast) {
	m.Channel = in.Channel
	m.StartsAt = in.StartsAt.UTC() // responses carry UTC, like the values read from the database
	m.EndsAt = nil
	if in.EndsAt != nil {
		endsAt := in.EndsAt.UTC()
		m.EndsAt = &endsAt
	}
	m.URL = in.URL
	m.Note = in.Note
}

type VenueInput struct {
	Name         string  `json:"name" validate:"required"`
	City         string  `json:"city" validate:"required"`
	Description  string  `json:"description"`
	PhotoURL     *string `json:"photo_url"`
	PhotoAuthor  *string `json:"photo_author"`
	PhotoLicence *string `json:"photo_licence"`
	LekkoCity    *string `json:"lekko_city"`
}

func (in *VenueInput) Validate(*gorm.DB) error {
	in.Name = strings.TrimSpace(in.Name)
	in.City = strings.TrimSpace(in.City)
	if in.Name == "" {
		return requiredError("name")
	}
	if in.City == "" {
		return requiredError("city")
	}

	in.PhotoURL = emptyToNil(in.PhotoURL)
	in.PhotoAuthor = emptyToNil(in.PhotoAuthor)
	in.PhotoLicence = emptyToNil(in.PhotoLicence)
	in.LekkoCity = emptyToNil(in.LekkoCity)
	return nil
}

func (in *VenueInput) Apply(m *models.Venue) {
	m.Name = in.Name
	m.City = in.City
	m.Description = in.Description
	m.PhotoURL = in.PhotoURL
	m.PhotoAuthor = in.PhotoAuthor
	m.PhotoLicence = in.PhotoLicence
	m.LekkoCity = in.LekkoCity
}

type NewsInput struct {
	Title           string  `json:"title" validate:"required"`
	Excerpt         string  `json:"excerpt"`
	Content         string  `json:"content" validate:"required"`
	ImageURL        *string `json:"image_url"`
	Category        string  `json:"category" validate:"omitempty,oneof=podsumowanie zapowiedz wywiad rozmowa felieton transmisje gra ksiazka film inne"`
	AuthorName      string  `json:"author_name"` // empty: the creating user's username
	CalendarEventID *uint   `json:"calendar_event_id"`
}

func (in *NewsInput) Validate(db *gorm.DB) error {
	in.Title = strings.TrimSpace(in.Title)
	in.AuthorName = strings.TrimSpace(in.AuthorName)
	if in.Title == "" {
		return requiredError("title")
	}
	if strings.TrimSpace(in.Content) == "" {
		return requiredError("content")
	}
	in.ImageURL = emptyToNil(in.ImageURL)

	if in.CalendarEventID != nil {
		return validateExists(db, &models.CalendarEvent{}, *in.CalendarEventID, "calendar_event_id")
	}
	return nil
}

func (in *NewsInput) Apply(m *models.News) {
	m.Title = in.Title
	m.Excerpt = in.Excerpt
	m.Content = in.Content
	m.ImageURL = in.ImageURL
	m.Category = in.Category
	if m.Category == "" {
		m.Category = models.DefaultNewsCategory
	}
	m.AuthorName = in.AuthorName
	m.CalendarEventID = in.CalendarEventID
}

type DisciplineInput struct {
	Name string `json:"name" validate:"required"`
	Type string `json:"type" validate:"required"`
}

func (in *DisciplineInput) Validate(*gorm.DB) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Type = strings.TrimSpace(in.Type)
	if in.Name == "" {
		return requiredError("name")
	}
	if in.Type == "" {
		return requiredError("type")
	}
	return nil
}

func (in *DisciplineInput) Apply(m *models.Discipline) {
	m.Name = in.Name
	m.Type = in.Type
}

func requiredError(field string) error {
	return httpio.AppValidationError{FieldPath: field, AppError: httpio.AppError{Message: "field is required"}}
}

// optional text fields are stored as NULL when empty
func emptyToNil(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func validateExists(db *gorm.DB, model any, id uint, field string) error {
	var count int64
	if err := db.Model(model).Where("id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return httpio.AppValidationError{FieldPath: field, AppError: httpio.AppError{Message: "must be an id of an existing record"}}
	}
	return nil
}
