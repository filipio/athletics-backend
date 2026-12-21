package controllers

import (
	"errors"
	"net/http"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// UniqueDisciplineName returns the duplicate name error when a concurrent save got past the BeforeSave check
func UniqueDisciplineName(next httpio.HandlerWithError) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		err := next(w, r)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_disciplines_lower_name" {
			return httpio.AppValidationError{FieldPath: "name", AppError: httpio.AppError{Message: "discipline already exists"}}
		}
		return err
	}
}

// DeleteDiscipline refuses to delete a discipline assigned to athletes, the links would be removed by the cascade
func DeleteDiscipline(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		err := deps.DB.Transaction(func(tx *gorm.DB) error {
			discipline, err := find[models.Discipline](tx, r)
			if err != nil {
				return err
			}

			var athletes int64
			if err := tx.Table("athletes_disciplines").Where("discipline_id = ?", discipline.ID).Count(&athletes).Error; err != nil {
				return err
			}
			if athletes > 0 {
				return httpio.AppValidationError{FieldPath: "athletes", AppError: httpio.AppError{Message: "discipline is assigned to athletes"}}
			}

			return tx.Delete(&discipline).Error
		})
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, httpio.AnyMap{})
	}
}
