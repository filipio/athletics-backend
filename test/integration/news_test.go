package controllers

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

func newsPayload(title string) httpio.AnyMap {
	return httpio.AnyMap{
		"title":             title,
		"excerpt":           "short summary",
		"content":           "first paragraph\n\nsecond paragraph",
		"image_url":         nil,
		"category":          "zapowiedz",
		"author_name":       "Redakcja",
		"calendar_event_id": nil,
	}
}

// createNews creates a post as admin and publishes it when asked
func createNews(t *testing.T, title string, publish bool) models.News {
	t.Helper()
	response, post, err := Post[models.News]("/api/v1/news", newsPayload(title))
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("failed to create news %q: %v", title, err)
	}
	if publish {
		response, post, err = Post[models.News](fmt.Sprintf("/api/v1/news/%d/publish", post.ID), nil)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("failed to publish news %q: %v", title, err)
		}
	}
	return *post
}

func TestNews(t *testing.T) {
	t.Run("editor creates a draft, edits, publishes and deletes it", func(t *testing.T) {
		cleanTables(&models.News{})
		token := editorToken(t)

		payload := newsPayload("Zażółć gęślą jaźń 2027!")
		payload["id"] = 999999          // ignored, not part of the input
		payload["status"] = "published" // ignored, posts start as drafts
		payload["slug"] = "my-own-slug" // ignored, derived from the title
		response, created, err := executeHttpWithToken[models.News]("POST", "/api/v1/news", payload, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.StatusCode)
		}
		if created.ID == 999999 || created.Slug != "zazolc-gesla-jazn-2027" || created.Status != "draft" ||
			created.PublishedAt != nil || created.Category != "zapowiedz" || created.AuthorName != "Redakcja" {
			t.Fatalf("unexpected created post: %+v", created)
		}

		// drafts are not public
		expectStatus(t, "GET", "/api/v1/news/"+created.Slug, nil, "", http.StatusNotFound)

		// the slug follows the title until the post is published
		payload = newsPayload("Nowy tytuł")
		payload["author_name"] = ""
		path := fmt.Sprintf("/api/v1/news/%d", created.ID)
		response, updated, err := executeHttpWithToken[models.News]("PUT", path, payload, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || updated.Slug != "nowy-tytul" || updated.AuthorName != "Redakcja" {
			t.Fatalf("unexpected update result %d: %+v", response.StatusCode, updated)
		}

		response, published, err := executeHttpWithToken[models.News]("POST", path+"/publish", nil, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || published.Status != "published" || published.PublishedAt == nil {
			t.Fatalf("unexpected publish result %d: %+v", response.StatusCode, published)
		}

		response, public, err := executeHttpAnonymous[models.News]("GET", "/api/v1/news/nowy-tytul", nil)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || public.Content != "first paragraph\n\nsecond paragraph" || public.ID != created.ID {
			t.Fatalf("unexpected public post %d: %+v", response.StatusCode, public)
		}

		// the slug is stable after the first publish, also when the post goes back to draft
		_, unpublished, _ := executeHttpWithToken[models.News]("POST", path+"/unpublish", nil, token)
		if unpublished.Status != "draft" || unpublished.PublishedAt == nil {
			t.Fatalf("unexpected unpublish result: %+v", unpublished)
		}
		expectStatus(t, "GET", "/api/v1/news/nowy-tytul", nil, "", http.StatusNotFound)

		_, renamed, _ := executeHttpWithToken[models.News]("PUT", path, newsPayload("Jeszcze inny tytuł"), token)
		if renamed.Slug != "nowy-tytul" || renamed.Title != "Jeszcze inny tytuł" || renamed.Status != "draft" {
			t.Fatalf("slug changed after publish: %+v", renamed)
		}

		_, republished, _ := executeHttpWithToken[models.News]("POST", path+"/publish", nil, token)
		if !republished.PublishedAt.Truncate(time.Microsecond).Equal(published.PublishedAt.Truncate(time.Microsecond)) {
			t.Fatalf("published_at changed on the second publish: %v != %v", republished.PublishedAt, published.PublishedAt)
		}

		expectStatus(t, "DELETE", path, nil, token, http.StatusOK)
		expectStatus(t, "GET", "/api/v1/admin"+path[len("/api/v1"):], nil, token, http.StatusNotFound)
	})

	t.Run("slugs are unique", func(t *testing.T) {
		cleanTables(&models.News{})

		first := createNews(t, "Ten sam tytuł", false)
		second := createNews(t, "Ten sam tytuł", false)
		third := createNews(t, "!!!", false)
		if first.Slug != "ten-sam-tytul" || second.Slug != "ten-sam-tytul-2" || third.Slug != "wpis" {
			t.Fatalf("unexpected slugs: %q, %q, %q", first.Slug, second.Slug, third.Slug)
		}
	})

	t.Run("author defaults to the creating user", func(t *testing.T) {
		cleanTables(&models.News{})
		payload := newsPayload("Bez autora")
		delete(payload, "author_name")
		delete(payload, "category")

		_, created, err := executeHttpWithToken[models.News]("POST", "/api/v1/news", payload, editorToken(t))
		if err != nil {
			t.Fatal(err)
		}
		if created.AuthorName != "editor@example.com" || created.Category != "inne" {
			t.Fatalf("unexpected defaults: %+v", created)
		}

		var stored models.News
		dbInstance.First(&stored, created.ID)
		if stored.AuthorID == nil {
			t.Fatal("author_id not stored")
		}
	})

	t.Run("public list has published posts only, without content, newest first", func(t *testing.T) {
		cleanTables(&models.News{})
		createNews(t, "Pierwszy", true)
		createNews(t, "Szkic", false)
		other := newsPayload("Felieton")
		other["category"] = "felieton"
		_, felieton, _ := Post[models.News]("/api/v1/news", other)
		Post[models.News](fmt.Sprintf("/api/v1/news/%d/publish", felieton.ID), nil)

		response, result, err := executeHttpAnonymous[httpio.PaginatedResponse]("GET", "/api/v1/news", nil)
		if err != nil {
			t.Fatal(err)
		}
		posts := result.Data.([]any)
		if response.StatusCode != http.StatusOK || len(posts) != 2 || result.PaginationInfo.TotalCount != 2 {
			t.Fatalf("expected 2 published posts, got %d: %v", response.StatusCode, posts)
		}
		newest := posts[0].(map[string]any)
		if newest["title"] != "Felieton" || newest["slug"] != "felieton" || newest["updated_at"] == nil || newest["author_name"] != "Redakcja" {
			t.Fatalf("unexpected first post: %v", newest)
		}
		if _, hasContent := newest["content"]; hasContent {
			t.Fatal("list items must not contain content")
		}

		_, result, _ = executeHttpAnonymous[httpio.PaginatedResponse]("GET", "/api/v1/news?category=zapowiedz", nil)
		if posts := result.Data.([]any); len(posts) != 1 || posts[0].(map[string]any)["title"] != "Pierwszy" {
			t.Fatalf("category filter failed: %v", posts)
		}

		// drafts can't be requested by anonymous users or plain users
		_, result, _ = executeHttpAnonymous[httpio.PaginatedResponse]("GET", "/api/v1/news?status=draft", nil)
		if len(result.Data.([]any)) != 2 {
			t.Fatalf("status filter must be ignored for public requests: %v", result.Data)
		}

		_, result, _ = executeHttpAnonymous[httpio.PaginatedResponse]("GET", "/api/v1/news?per_page=1&page_no=2", nil)
		if posts := result.Data.([]any); len(posts) != 1 || posts[0].(map[string]any)["title"] != "Pierwszy" || result.PaginationInfo.TotalPages != 2 {
			t.Fatalf("pagination failed: %v %+v", posts, result.PaginationInfo)
		}
	})

	t.Run("editor list includes drafts", func(t *testing.T) {
		cleanTables(&models.News{})
		createNews(t, "Opublikowany", true)
		draft := createNews(t, "Szkic", false)
		token := editorToken(t)

		response, result, err := executeHttpWithToken[httpio.PaginatedResponse]("GET", "/api/v1/admin/news", nil, token)
		if err != nil {
			t.Fatal(err)
		}
		if posts := result.Data.([]any); response.StatusCode != http.StatusOK || len(posts) != 2 || posts[0].(map[string]any)["title"] != "Szkic" {
			t.Fatalf("expected both posts with the draft first, got %d: %v", response.StatusCode, result.Data)
		}

		_, result, _ = executeHttpWithToken[httpio.PaginatedResponse]("GET", "/api/v1/admin/news?status=published", nil, token)
		if posts := result.Data.([]any); len(posts) != 1 || posts[0].(map[string]any)["title"] != "Opublikowany" {
			t.Fatalf("status filter failed: %v", posts)
		}

		response, post, err := executeHttpWithToken[models.News]("GET", fmt.Sprintf("/api/v1/admin/news/%d", draft.ID), nil, token)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || post.Content == "" || post.Status != "draft" {
			t.Fatalf("unexpected draft %d: %+v", response.StatusCode, post)
		}
	})

	t.Run("post can be linked to a calendar event", func(t *testing.T) {
		cleanTables(&models.News{})

		cleanTables(&models.CalendarEvent{})

		payload := newsPayload("O mityngu")
		payload["calendar_event_id"] = 987654321
		expectStatus(t, "POST", "/api/v1/news", payload, adminToken, http.StatusBadRequest)

		event := createCalendarEvent(t, calendarPayload("Memoriał", "2027-08-22"))
		payload["calendar_event_id"] = event["id"]
		response, created, err := Post[models.News]("/api/v1/news", payload)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || created.CalendarEventID == nil || float64(*created.CalendarEventID) != event["id"] {
			t.Fatalf("unexpected linked post %d: %+v", response.StatusCode, created)
		}

		// deleting the meeting keeps the post
		expectStatus(t, "DELETE", fmt.Sprintf("/api/v1/calendar/%v", event["id"]), nil, adminToken, http.StatusOK)
		_, kept, _ := Get[models.News](fmt.Sprintf("/api/v1/admin/news/%d", created.ID))
		if kept.ID != created.ID || kept.CalendarEventID != nil {
			t.Fatalf("expected the post without the link, got %+v", kept)
		}
	})

	t.Run("permissions", func(t *testing.T) {
		cleanTables(&models.News{})
		post := createNews(t, "Opublikowany", true)
		path := fmt.Sprintf("/api/v1/news/%d", post.ID)
		adminPath := fmt.Sprintf("/api/v1/admin/news/%d", post.ID)

		for _, token := range []string{"", userToken(t), organizerToken(t)} {
			expectStatus(t, "GET", "/api/v1/news", nil, token, http.StatusOK)
			expectStatus(t, "GET", "/api/v1/news/"+post.Slug, nil, token, http.StatusOK)

			expectStatus(t, "GET", "/api/v1/admin/news", nil, token, http.StatusUnauthorized)
			expectStatus(t, "GET", adminPath, nil, token, http.StatusUnauthorized)
			expectStatus(t, "POST", "/api/v1/news", newsPayload("x"), token, http.StatusUnauthorized)
			expectStatus(t, "PUT", path, newsPayload("x"), token, http.StatusUnauthorized)
			expectStatus(t, "POST", path+"/publish", nil, token, http.StatusUnauthorized)
			expectStatus(t, "POST", path+"/unpublish", nil, token, http.StatusUnauthorized)
			expectStatus(t, "DELETE", path, nil, token, http.StatusUnauthorized)
		}

		for _, token := range []string{editorToken(t), adminToken} {
			expectStatus(t, "GET", "/api/v1/admin/news", nil, token, http.StatusOK)
			expectStatus(t, "GET", adminPath, nil, token, http.StatusOK)
			expectStatus(t, "PUT", path, newsPayload("Opublikowany"), token, http.StatusOK)
			expectStatus(t, "POST", path+"/unpublish", nil, token, http.StatusOK)
			expectStatus(t, "POST", path+"/publish", nil, token, http.StatusOK)
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		for _, change := range []httpio.AnyMap{
			{"title": ""},
			{"title": "   "},
			{"content": ""},
			{"category": "sport"},
		} {
			payload := newsPayload("Tytuł")
			for key, value := range change {
				payload[key] = value
			}
			response, result, err := Post[httpio.ErrorsResponse]("/api/v1/news", payload)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusBadRequest || result.ErrorType != "validation_error" {
				t.Errorf("%v: expected 400 validation_error, got %d %v", change, response.StatusCode, result)
			}
		}

		expectStatus(t, "PUT", "/api/v1/news/987654321", newsPayload("x"), adminToken, http.StatusNotFound)
	})
}
