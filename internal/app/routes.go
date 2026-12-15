package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/filipio/athletics-backend/internal/controllers"
	m "github.com/filipio/athletics-backend/internal/middleware"
	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
)

// Contains all the routes of the application. This is the only place where routes are defined.
func addRoutes(mux *http.ServeMux, deps *config.Dependencies) {
	auth := m.NewAuthMiddleware(deps)
	authLimit := m.NewRateLimiter(30, time.Minute)
	registrationLimit := m.NewRateLimiter(10, 15*time.Minute)

	handle := func(pattern string, handler httpio.HandlerWithError) {
		mux.Handle(pattern, m.ErrorsMiddleware(handler))
	}

	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /api/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := deps.DB.Exec("SELECT 1").Error; err != nil {
			slog.Error("readiness check failed", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	// auth
	handle("POST /api/v1/auth/register/request-verification", registrationLimit.Limit(controllers.RequestVerification(deps)))
	handle("POST /api/v1/auth/verify-email", authLimit.Limit(controllers.VerifyEmail(deps)))
	handle("POST /api/v1/login", authLimit.Limit(controllers.Login(deps)))
	handle("POST /api/v1/auth/refresh", authLimit.Limit(controllers.RefreshToken(deps)))
	handle("POST /api/v1/auth/logout", auth.UserOnly(controllers.Logout(deps)))

	// users (admin)
	handle("GET /api/v1/users", auth.AdminOnly(controllers.GetAll[models.User](deps)))
	handle("GET /api/v1/users/{id}", auth.AdminOnly(controllers.Get[models.User](deps)))
	handle("POST /api/v1/users", auth.AdminOnly(controllers.CreateUser(deps)))
	handle("PUT /api/v1/users/{id}", auth.AdminOnly(controllers.UpdateUser(deps)))
	handle("DELETE /api/v1/users/{id}", auth.AdminOnly(controllers.Delete[models.User](deps)))

	// current user
	handle("GET /api/v1/users/me", auth.UserOnly(controllers.Get[models.User](deps)))
	handle("GET /api/v1/users/me/ranking", auth.UserOnly(controllers.GetMyRanking(deps)))
	handle("GET /api/v1/users/me/answers", auth.UserOnly(controllers.GetAll[models.Answer](deps)))
	handle("GET /api/v1/users/me/answers/{id}", auth.UserOnly(controllers.Get[models.Answer](deps)))
	handle("POST /api/v1/users/me/answers", auth.UserOnly(controllers.CreateAnswer(deps)))
	handle("PUT /api/v1/users/me/answers/{id}", auth.UserOnly(controllers.UpdateAnswer(deps)))
	handle("DELETE /api/v1/users/me/answers/{id}", auth.UserOnly(controllers.Delete[models.Answer](deps)))

	// athletes & disciplines
	handle("GET /api/v1/athletes", auth.UserOnly(controllers.GetAll[models.Athlete](deps)))
	handle("GET /api/v1/athletes/{id}", auth.UserOnly(controllers.Get[models.Athlete](deps)))
	handle("GET /api/v1/disciplines", auth.UserOnly(controllers.GetAll[models.Discipline](deps)))
	handle("GET /api/v1/disciplines/{id}", auth.UserOnly(controllers.Get[models.Discipline](deps)))

	// typer
	handle("GET /api/v1/events", auth.UserOnly(controllers.GetAll[models.Event](deps)))
	handle("GET /api/v1/events/{id}", auth.UserOnly(controllers.Get[models.Event](deps)))
	handle("POST /api/v1/events", auth.OrganizerOnly(controllers.Create[models.Event, controllers.EventInput](deps)))
	handle("PUT /api/v1/events/{id}", auth.OrganizerOnly(controllers.Update[models.Event, controllers.EventInput](deps)))
	handle("DELETE /api/v1/events/{id}", auth.OrganizerOnly(controllers.Delete[models.Event](deps)))
	handle("POST /api/v1/events/{id}/publish", auth.OrganizerOnly(controllers.PublishEvent(deps)))
	handle("POST /api/v1/events/{id}/unpublish", auth.OrganizerOnly(controllers.UnpublishEvent(deps)))

	handle("GET /api/v1/questions", auth.UserOnly(controllers.GetAll[models.Question](deps)))
	handle("GET /api/v1/questions/{id}", auth.UserOnly(controllers.Get[models.Question](deps)))
	handle("POST /api/v1/questions", auth.OrganizerOnly(controllers.CreateQuestion(deps)))
	handle("PUT /api/v1/questions/{id}", auth.OrganizerOnly(controllers.UpdateQuestion(deps)))
	handle("DELETE /api/v1/questions/{id}", auth.OrganizerOnly(controllers.Delete[models.Question](deps)))

	handle("GET /api/v1/answers", auth.UserOnly(controllers.GetAll[models.Answer](deps)))
	handle("GET /api/v1/answers/{id}", auth.UserOnly(controllers.Get[models.Answer](deps)))

	handle("GET /api/v1/ranking", auth.UserOnly(controllers.GetRanking(deps)))

	// news (public read of published posts, editor write)
	handle("GET /api/v1/news", controllers.GetAllNews(deps))
	handle("GET /api/v1/news/{slug}", controllers.GetNewsBySlug(deps))
	handle("GET /api/v1/admin/news", auth.EditorOnly(controllers.GetAllNews(deps)))
	handle("GET /api/v1/admin/news/{id}", auth.EditorOnly(controllers.Get[models.News](deps)))
	handle("POST /api/v1/news", auth.EditorOnly(controllers.CreateNews(deps)))
	handle("PUT /api/v1/news/{id}", auth.EditorOnly(controllers.UpdateNews(deps)))
	handle("DELETE /api/v1/news/{id}", auth.EditorOnly(controllers.Delete[models.News](deps)))
	handle("POST /api/v1/news/{id}/publish", auth.EditorOnly(controllers.PublishNews(deps)))
	handle("POST /api/v1/news/{id}/unpublish", auth.EditorOnly(controllers.UnpublishNews(deps)))

	// calendar (public read, editor write); {id} is the numeric id or the slug
	handle("GET /api/v1/calendar", controllers.List[models.CalendarEvent](deps, "calendar_events.start_date, calendar_events.id", nil))
	handle("GET /api/v1/calendar/{id}", controllers.Get[models.CalendarEvent](deps))
	handle("POST /api/v1/calendar", auth.EditorOnly(controllers.Create[models.CalendarEvent, controllers.CalendarEventInput](deps)))
	handle("PUT /api/v1/calendar/{id}", auth.EditorOnly(controllers.Update[models.CalendarEvent, controllers.CalendarEventInput](deps)))
	handle("DELETE /api/v1/calendar/{id}", auth.EditorOnly(controllers.Delete[models.CalendarEvent](deps)))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		httpio.Encode(w, r, http.StatusNotFound, httpio.ErrorsResponse{
			ErrorType: "not_found_error",
			Details:   "path not found",
		})
	})
}
