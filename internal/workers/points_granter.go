package workers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	args "github.com/filipio/athletics-backend/internal/workers/args"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

const numericAnswerEpsilon = 0.001

type PointsGranterWorker struct {
	river.WorkerDefaults[args.PointsGranterArgs]
	deps *config.Dependencies
}

func NewPointsGranterWorker(deps *config.Dependencies) *PointsGranterWorker {
	return &PointsGranterWorker{deps: deps}
}

// Work grants points for all answers of a question once its correct answer is known
func (w *PointsGranterWorker) Work(ctx context.Context, job *river.Job[args.PointsGranterArgs]) error {
	db := w.deps.DB.WithContext(ctx)

	var question models.Question
	err := db.First(&question, job.Args.QuestionID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	if question.CorrectAnswer == nil {
		return nil
	}

	return db.Transaction(func(tx *gorm.DB) error {
		var answers []models.Answer
		if err := tx.Where("question_id = ?", question.ID).Find(&answers).Error; err != nil {
			return err
		}

		grantedAt := time.Now().UTC()
		for _, answer := range answers {
			var points uint
			if isCorrect(question, answer) {
				points = question.Points
			}

			err := tx.Model(&answer).Updates(map[string]any{
				"points":            points,
				"points_granted_at": grantedAt,
			}).Error
			if err != nil {
				return err
			}
		}

		return nil
	})
}

func isCorrect(question models.Question, answer models.Answer) bool {
	if question.Type != "numeric_value" {
		// both values are read from jsonb columns, so their encoding is normalized
		return bytes.Equal(answer.Content.JSON, question.CorrectAnswer.JSON)
	}

	var given, correct models.NumericValueAnswer
	if json.Unmarshal(answer.Content.JSON, &given) != nil || json.Unmarshal(question.CorrectAnswer.JSON, &correct) != nil {
		return false
	}
	if given.Value == nil || correct.Value == nil {
		return false
	}

	return math.Abs(*given.Value-*correct.Value) < numericAnswerEpsilon
}
