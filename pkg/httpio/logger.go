package httpio

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// logs to stdout, or to $LOG_PATH/app.log in prod when LOG_PATH is set
func SetupLogger() {
	var output io.Writer = os.Stdout

	if logPath := os.Getenv("LOG_PATH"); os.Getenv("APP_ENV") == "prod" && logPath != "" {
		logFile, err := os.OpenFile(filepath.Join(logPath, "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0640)
		if err != nil {
			slog.Error("error occurred while opening log file", "error", err)
			panic(err)
		}
		output = logFile
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(output, nil)))
}
