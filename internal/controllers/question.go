package controllers

import (
	"net/http"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/internal/workers/args"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func CreateQuestion(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[QuestionInput](r, deps.DB)
		if err != nil {
			return err
		}

		if input.CorrectAnswer != nil {
			return httpio.AppValidationError{
				FieldPath: "correct_answer",
				AppError:  httpio.AppError{Message: "must be null for POST requests"},
			}
		}

		var question models.Question
		input.Apply(&question)

		if err := deps.DB.Omit(clause.Associations).Create(&question).Error; err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusCreated, question.BuildResponse())
	}
}

// UpdateQuestion saves the question and (re)grants points for its answers in the background
func UpdateQuestion(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[QuestionInput](r, deps.DB)
		if err != nil {
			return err
		}

		question, err := find[models.Question](deps.DB, r)
		if err != nil {
			return err
		}

		input.Apply(&question)

		err = deps.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Omit(clause.Associations).Save(&question).Error; err != nil {
				return err
			}

			_, err := deps.Workers.InsertTx(r.Context(), tx, args.PointsGranterArgs{QuestionID: question.ID})
			return err
		})
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, question.BuildResponse())
	}
}
