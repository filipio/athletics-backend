package controllers

import (
	"net/http"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func CreateUser(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[CreateUserInput](r, deps.DB)
		if err != nil {
			return err
		}

		user := models.User{Email: input.Email, Username: input.Username}
		if err := user.SetPassword(input.Password); err != nil {
			return err
		}

		roleNames := input.Roles
		if len(roleNames) == 0 {
			roleNames = []string{httpio.UserRole}
		}

		err = deps.DB.Transaction(func(tx *gorm.DB) error {
			if err := ensureEmailFree(tx, user.Email, 0); err != nil {
				return err
			}
			if err := tx.Omit(clause.Associations).Create(&user).Error; err != nil {
				return err
			}
			return replaceRoles(tx, &user, roleNames)
		})
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, user.BuildResponse())
	}
}

// UpdateUser updates profile fields; password and roles are changed only when provided
func UpdateUser(deps *config.Dependencies) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		input, err := httpio.DecodeAndValidate[UpdateUserInput](r, deps.DB)
		if err != nil {
			return err
		}

		user, err := find[models.User](deps.DB, r)
		if err != nil {
			return err
		}

		user.Email = input.Email
		user.Username = input.Username
		if input.Password != "" {
			if err := user.SetPassword(input.Password); err != nil {
				return err
			}
		}

		err = deps.DB.Transaction(func(tx *gorm.DB) error {
			if err := ensureEmailFree(tx, user.Email, user.ID); err != nil {
				return err
			}
			if err := tx.Omit(clause.Associations).Save(&user).Error; err != nil {
				return err
			}
			if input.Roles == nil {
				return nil
			}
			return replaceRoles(tx, &user, input.Roles)
		})
		if err != nil {
			return err
		}

		return httpio.Encode(w, r, http.StatusOK, user.BuildResponse())
	}
}

func ensureEmailFree(db *gorm.DB, email string, exceptID uint) error {
	taken, err := emailTaken(db, email, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return httpio.EmailAlreadyExistsError{}
	}
	return nil
}

func replaceRoles(db *gorm.DB, user *models.User, roleNames []string) error {
	var roles []models.Role
	if err := db.Where("name IN ?", roleNames).Find(&roles).Error; err != nil {
		return err
	}
	if err := db.Model(user).Association("Roles").Replace(roles); err != nil {
		return err
	}
	user.Roles = roles
	return nil
}
