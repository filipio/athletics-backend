package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/filipio/athletics-backend/pkg/httpio"
)

// marks requests under /users/me, so models only return the current user's records
func OnlyCurrentUserMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimSuffix(r.URL.Path, "/")
		_, after, found := strings.Cut(path, httpio.OnlyCurrentUserPath)
		onlyCurrentUser := found && (after == "" || strings.HasPrefix(after, "/"))

		ctx := context.WithValue(r.Context(), httpio.OnlyCurrentUserContextKey, onlyCurrentUser)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
