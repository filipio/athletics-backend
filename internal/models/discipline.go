package models

import (
	"github.com/filipio/athletics-backend/pkg/httpio"
	"gorm.io/gorm"
)

type Discipline struct {
	AppModel
	Name     string    `json:"name" gorm:"not null;uniqueIndex:idx_disciplines_lower_name,expression:lower(name)"`
	Type     string    `json:"type" gorm:"not null"`
	Athletes []Athlete `json:"athletes" gorm:"many2many:athletes_disciplines;constraint:OnDelete:CASCADE"`
}

type DisciplineResponse struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

func (m Discipline) BuildResponse() any {
	return DisciplineResponse{
		ID:   m.ID,
		Name: m.Name,
		Type: m.Type,
	}
}

// The athlete import matches disciplines by name ignoring case, so names must be unique that way.
func (m *Discipline) BeforeSave(tx *gorm.DB) error {
	var count int64
	err := tx.Session(&gorm.Session{NewDB: true}).Model(&Discipline{}).Where("LOWER(name) = LOWER(?) AND id <> ?", m.Name, m.ID).Count(&count).Error
	if err != nil {
		return err
	}
	if count > 0 {
		return httpio.AppValidationError{FieldPath: "name", AppError: httpio.AppError{Message: "discipline already exists"}}
	}
	return nil
}
