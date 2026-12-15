package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/filipio/athletics-backend/internal/email"
	m "github.com/filipio/athletics-backend/internal/middleware"
	"github.com/filipio/athletics-backend/internal/models"
	"github.com/filipio/athletics-backend/internal/workers"
	"github.com/filipio/athletics-backend/pkg/config"
	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/joho/godotenv"
	"github.com/riverqueue/river"
	"github.com/rs/cors"
	"gorm.io/gorm"
)

const shutdownTimeout = 10 * time.Second

func seed(db *gorm.DB) error {
	roles := map[string]*models.Role{}
	for _, name := range []string{httpio.AdminRole, httpio.UserRole, httpio.OrganizerRole, httpio.EditorRole} {
		role := models.Role{Name: name}
		if err := db.FirstOrCreate(&role, models.Role{Name: name}).Error; err != nil {
			return err
		}
		roles[name] = &role
	}

	adminEmail := os.Getenv("ADMIN_EMAIL")
	adminPassword := os.Getenv("ADMIN_PASSWORD")
	adminUsername := os.Getenv("ADMIN_USERNAME")
	if adminEmail == "" || adminPassword == "" || adminUsername == "" {
		return nil
	}

	var admin models.User
	err := db.Where("email = ?", adminEmail).First(&admin).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		admin = models.User{Email: adminEmail, Username: adminUsername}
		if err := admin.SetPassword(adminPassword); err != nil {
			return err
		}
		if err := db.Create(&admin).Error; err != nil {
			return err
		}
	case err != nil:
		return err
	case !models.IsPasswordHash(admin.Password):
		// admins seeded by older versions had a plain text password
		if err := admin.SetPassword(adminPassword); err != nil {
			return err
		}
		if err := db.Model(&admin).Update("password", admin.Password).Error; err != nil {
			return err
		}
	}

	return db.Model(&admin).Association("Roles").Append(roles[httpio.AdminRole])
}

// the only function to be used in order to add new workers
func appWorkers(deps *config.Dependencies) *river.Workers {
	riverWorkers := river.NewWorkers()

	river.AddWorker(riverWorkers, workers.NewPointsGranterWorker(deps))

	return riverWorkers
}

func Run(ctx context.Context, envPath string) error {
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if os.Getenv("APP_ENV") != "prod" {
		if err := godotenv.Load(envPath); err != nil {
			return fmt.Errorf("loading %s: %w", envPath, err)
		}
	}

	httpio.SetupLogger()

	if os.Getenv("JWT_SIGNING_SECRET") == "" {
		return errors.New("JWT_SIGNING_SECRET must be set")
	}

	db := config.DatabaseConnection()
	slog.Info("established connection to database")

	if err := seed(db); err != nil {
		return fmt.Errorf("seeding database: %w", err)
	}
	slog.Info("seeded database")

	httpio.RegisterValidations(db)

	deps := config.NewDependencies(db, nil, email.GetDefaultEmailSender())

	workersClient := config.SetupWorkersClient(ctx, db, appWorkers(deps))
	deps.Workers = workersClient.InsertClient
	slog.Info("started workers client")

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%s", os.Getenv("PORT")),
		Handler:           newServerHandler(deps),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "address", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("listening and serving: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()

	// stop accepting requests first, so in-flight requests can still enqueue jobs
	httpErr := httpServer.Shutdown(shutdownCtx)
	workersErr := workersClient.Shutdown(shutdownCtx)

	return errors.Join(httpErr, workersErr)
}

func newServerHandler(deps *config.Dependencies) http.Handler {
	mux := http.NewServeMux()
	addRoutes(mux, deps)

	c := cors.New(cors.Options{
		AllowedOrigins:   allowedOrigins(),
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization"},
		AllowCredentials: true,
	})

	var handler http.Handler = c.Handler(mux)
	handler = m.OnlyCurrentUserMiddleware(handler)
	handler = m.BodyLimitMiddleware(handler)
	handler = m.RecoverMiddleware(handler)
	handler = m.LoggingMiddleware(handler)

	return handler
}

// CORS_ALLOWED_ORIGINS is a comma separated list of origins
func allowedOrigins() []string {
	raw := os.Getenv("CORS_ALLOWED_ORIGINS")
	if raw == "" {
		return []string{"http://localhost:3000"}
	}

	var origins []string
	for origin := range strings.SplitSeq(raw, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}
