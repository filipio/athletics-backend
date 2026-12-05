package controllers

import (
	"net/http"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func CreateAnswer(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		db := deps.DB
		input, err := httpio.DecodeAndValidate[CreateAnswerInput](r, db)
		if err != nil {
			return err
		}

		user := r.Context().Value(httpio.UserContextKey).(models.User)

		var existing int64
		if err := db.Model(&models.Answer{}).Where("user_id = ? AND question_id = ?", user.ID, input.QuestionID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return httpio.AppValidationError{
				FieldPath: "question_id",
				AppError:  httpio.AppError{Message: "already answered by current user"},
			}
		}

		answer := models.Answer{
			UserID:     user.ID,
			QuestionID: input.QuestionID,
			Content:    input.Content,
		}
		if err := db.Create(&answer).Error; err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusCreated, answer.BuildResponse())
	}
}

// UpdateAnswer changes the content of the current user's answer while its event is open
func UpdateAnswer(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		db := deps.DB
		input, err := httpio.DecodeAndValidate[UpdateAnswerInput](r, db)
		if err != nil {
			return err
		}

		answer, err := find[models.Answer](db, r)
		if err != nil {
			return err
		}

		if answer.PointsGrantedAt != nil {
			return httpio.AppValidationError{
				FieldPath: "question_id",
				AppError:  httpio.AppError{Message: "points already granted"},
			}
		}

		if err := validateAnswer(db, answer.QuestionID, &input.Content); err != nil {
			return err
		}

		answer.Content = input.Content
		if err := db.Model(&answer).Update("content", answer.Content).Error; err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, answer.BuildResponse())
	}
}
