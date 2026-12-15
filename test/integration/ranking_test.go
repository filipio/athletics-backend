package controllers

import (
	"net/http"
	"testing"
	"time"

	"github.com/filipio/athletics-backend/internal/controllers"
	"github.com/filipio/athletics-backend/internal/models"
	"gorm.io/datatypes"
)

func TestRanking(t *testing.T) {
	cleanTables(&models.Answer{}, &models.Question{}, &models.TyperEvent{})

	token := createUser(t, "ranking-low@example.com", "low-password")
	createUser(t, "ranking-high@example.com", "high-password")

	var low, high models.User
	dbInstance.Where("email = ?", "ranking-low@example.com").First(&low)
	dbInstance.Where("email = ?", "ranking-high@example.com").First(&high)

	event := models.TyperEvent{Name: "Ranking event", Deadline: time.Now().Add(-time.Hour), Status: "published"}
	if err := dbInstance.Create(&event).Error; err != nil {
		t.Fatal(err)
	}
	questions := []models.Question{
		{EventID: event.ID, Content: "q1", Type: "numeric_value", Points: 5},
		{EventID: event.ID, Content: "q2", Type: "numeric_value", Points: 5},
	}
	if err := dbInstance.Create(&questions).Error; err != nil {
		t.Fatal(err)
	}
	content := models.AnswerOfQuestion{JSON: datatypes.JSON(`{"value": 1}`)}
	answers := []models.Answer{
		{UserID: low.ID, QuestionID: questions[0].ID, Content: content, Points: 1},
		{UserID: low.ID, QuestionID: questions[1].ID, Content: content, Points: 1},
		{UserID: high.ID, QuestionID: questions[0].ID, Content: content, Points: 5},
		{UserID: high.ID, QuestionID: questions[1].ID, Content: content, Points: 0},
	}
	if err := dbInstance.Create(&answers).Error; err != nil {
		t.Fatal(err)
	}

	type rankingResponse struct {
		Data []controllers.RankingItem `json:"data"`
	}

	response, result, err := executeHttpWithToken[rankingResponse]("GET", "/api/v1/ranking", nil, token)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.StatusCode)
	}

	expected := []controllers.RankingItem{
		{UserID: high.ID, Username: high.Username, TotalPoints: 5},
		{UserID: low.ID, Username: low.Username, TotalPoints: 2},
	}
	if len(result.Data) != len(expected) {
		t.Fatalf("expected %d rows, got %+v", len(expected), result.Data)
	}
	for i, row := range result.Data {
		if row != expected[i] {
			t.Errorf("row %d: expected %+v, got %+v", i, expected[i], row)
		}
	}
}
