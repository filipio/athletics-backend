package controllers

import (
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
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

func (in EventInput) Apply(m *models.Event) {
	m.Name = in.Name
	m.Description = in.Description
	m.Deadline = in.Deadline
	if in.Status != "" {
		m.Status = in.Status
	}
}

type QuestionInput struct {
	EventID       uint                     `json:"event_id" validate:"required,id_of=event"`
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

	var event models.Event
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
	Title       string    `json:"title" validate:"required"`
	Date        time.Time `json:"date" validate:"required"`
	Description *string   `json:"description"`
}

func (in CalendarEventInput) Validate(*gorm.DB) error { return nil }

func (in CalendarEventInput) Apply(m *models.CalendarEvent) {
	m.Title = in.Title
	m.Date = in.Date
	m.Description = in.Description
}
