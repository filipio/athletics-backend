package models

import (
	"net/http"

	"gorm.io/gorm"
)

type Question struct {
	AppModel
	EventID       uint              `json:"event_id" gorm:"not null"`
	Content       string            `json:"content" gorm:"not null"`
	CorrectAnswer *AnswerOfQuestion `json:"correct_answer"`
	Type          string            `json:"type" gorm:"not null"`
	Answers       []Answer          `json:"answers,omitempty" gorm:"foreignKey:QuestionID;constraint:OnDelete:CASCADE"`
	Points        uint              `json:"points" gorm:"not null;default:1"`
}

func (m Question) GetAllQuery(db *gorm.DB, r *http.Request) (*gorm.DB, error) {
	db, err := byIds(db, r)
	if err != nil {
		return nil, err
	}
	db = visibleQuestions(db, r)

	if r.URL.Query().Has("event_id") {
		db = db.Where("questions.event_id = ?", r.URL.Query().Get("event_id"))
	}

	return db, nil
}

func (m Question) GetQuery(db *gorm.DB, r *http.Request) *gorm.DB {
	return GetByIdQuery(visibleQuestions(db, r), r)
}

func (m Question) BuildResponse() any {
	return m
}

// questions of draft events are hidden from users
func visibleQuestions(db *gorm.DB, r *http.Request) *gorm.DB {
	if isOrganizerOrAdmin(r) {
		return db
	}

	publishedEvents := newQuery(db).Model(&TyperEvent{}).Select("id").Where("status = ?", EventStatusPublished)
	return db.Where("questions.event_id IN (?)", publishedEvents)
}
