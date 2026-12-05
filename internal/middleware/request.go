package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/filipio/athletics-backend/pkg/httpio"
)

// RecoverMiddleware turns panics into a JSON 500 response
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				slog.Error("panic while handling request", "method", r.Method, "uri", r.RequestURI, "panic", rec, "stack", string(debug.Stack()))
				httpio.Encode(w, r, http.StatusInternalServerError, httpio.ErrorsResponse{
					ErrorType: "internal_server_error",
					Details:   "internal server error",
				})
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// BodyLimitMiddleware caps the size of request bodies
func BodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, httpio.MaxRequestBodyBytes)
		next.ServeHTTP(w, r)
	})
}
