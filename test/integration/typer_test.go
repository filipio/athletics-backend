package controllers

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func TestTyper(t *testing.T) {
	cleanTables(&models.Answer{}, &models.Question{}, &models.TyperEvent{})

	alice := createUser(t, "alice@example.com", "alice-password")
	bob := createUser(t, "bob@example.com", "bob-password")

	_, event, err := Post[models.TyperEvent]("/api/v1/events", httpio.AnyMap{
		"name":     "World Championships",
		"deadline": time.Now().Add(time.Hour),
		"status":   "published",
	})
	if err != nil {
		t.Fatal(err)
	}

	response, question, err := Post[models.Question]("/api/v1/questions", httpio.AnyMap{
		"event_id": event.ID,
		"content":  "How many medals?",
		"type":     "numeric_value",
		"points":   3,
	})
	if err != nil || response.StatusCode != http.StatusCreated {
		t.Fatalf("failed to create question: %v %d", err, response.StatusCode)
	}

	var aliceAnswer models.Answer

	t.Run("user answers open question; points can't be set by client", func(t *testing.T) {
		response, answer, err := executeHttpWithToken[models.Answer]("POST", "/api/v1/users/me/answers", httpio.AnyMap{
			"question_id": question.ID,
			"content":     httpio.AnyMap{"value": 0},
			"points":      100,
		}, alice)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusCreated || answer.Points != 0 {
			t.Fatalf("unexpected answer %d: %+v", response.StatusCode, answer)
		}
		aliceAnswer = *answer

		response, _, _ = executeHttpWithToken[httpio.ErrorsResponse]("POST", "/api/v1/users/me/answers", httpio.AnyMap{
			"question_id": question.ID,
			"content":     httpio.AnyMap{"value": 1},
		}, alice)
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for duplicate answer, got %d", response.StatusCode)
		}

		response, _, _ = executeHttpWithToken[models.Answer]("POST", "/api/v1/users/me/answers", httpio.AnyMap{
			"question_id": question.ID,
			"content":     httpio.AnyMap{"value": 5},
		}, bob)
		if response.StatusCode != http.StatusCreated {
			t.Fatalf("expected 201, got %d", response.StatusCode)
		}
	})

	t.Run("answers of others are hidden until the event closes", func(t *testing.T) {
		response, result, err := executeHttpWithToken[httpio.PaginatedResponse]("GET", fmt.Sprintf("/api/v1/answers?event_id=%d", event.ID), nil, bob)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || len(result.Data.([]any)) != 1 {
			t.Fatalf("expected only bob's answer, got %d: %v", response.StatusCode, result.Data)
		}

		response, _, _ = executeHttpWithToken[httpio.ErrorsResponse]("GET", fmt.Sprintf("/api/v1/answers/%d", aliceAnswer.ID), nil, bob)
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 for alice's answer, got %d", response.StatusCode)
		}

		response, _, _ = executeHttpWithToken[httpio.ErrorsResponse]("PUT", fmt.Sprintf("/api/v1/users/me/answers/%d", aliceAnswer.ID), httpio.AnyMap{
			"content": httpio.AnyMap{"value": 7},
		}, bob)
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 when updating someone else's answer, got %d", response.StatusCode)
		}
	})

	t.Run("setting the correct answer grants points", func(t *testing.T) {
		response, _, err := Put[models.Question](fmt.Sprintf("/api/v1/questions/%d", question.ID), httpio.AnyMap{
			"event_id":       event.ID,
			"content":        "How many medals?",
			"type":           "numeric_value",
			"points":         3,
			"correct_answer": httpio.AnyMap{"value": 0},
		})
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("failed to update question: %v %d", err, response.StatusCode)
		}

		deadline := time.Now().Add(5 * time.Second)
		for {
			var answer models.Answer
			dbInstance.First(&answer, aliceAnswer.ID)
			if answer.PointsGrantedAt != nil {
				if answer.Points != 3 {
					t.Fatalf("expected 3 points, got %d", answer.Points)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("points were not granted in time")
			}
			time.Sleep(100 * time.Millisecond)
		}

		response, _, _ = executeHttpWithToken[httpio.ErrorsResponse]("PUT", fmt.Sprintf("/api/v1/users/me/answers/%d", aliceAnswer.ID), httpio.AnyMap{
			"content": httpio.AnyMap{"value": 7},
		}, alice)
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 after points were granted, got %d", response.StatusCode)
		}
	})

	t.Run("users don't see questions of draft events", func(t *testing.T) {
		dbInstance.Model(&models.TyperEvent{}).Where("id = ?", event.ID).Update("status", models.EventStatusDraft)
		defer dbInstance.Model(&models.TyperEvent{}).Where("id = ?", event.ID).Update("status", models.EventStatusPublished)

		response, result, err := executeHttpWithToken[httpio.PaginatedResponse]("GET", fmt.Sprintf("/api/v1/questions?event_id=%d", event.ID), nil, bob)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || len(result.Data.([]any)) != 0 {
			t.Fatalf("expected no questions, got %d: %v", response.StatusCode, result.Data)
		}
	})
}
