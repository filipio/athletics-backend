package middleware

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/filipio/athletics-backend/pkg/httpio"
	"github.com/go-playground/validator/v10"
)

func ErrorsMiddleware(next httpio.HandlerWithError) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := next(w, r); err != nil {
			status, response := errorResponse(err)
			if status == http.StatusInternalServerError {
				slog.Error("request failed", "method", r.Method, "uri", r.RequestURI, "error", err)
			}
			httpio.Encode(w, r, status, response)
		}
	})
}

func authError(details string) (int, httpio.ErrorsResponse) {
	return http.StatusUnauthorized, httpio.ErrorsResponse{ErrorType: "auth_error", Details: details}
}

// maps errors to responses; unknown errors become a 500 without internal details
func errorResponse(err error) (int, httpio.ErrorsResponse) {
	switch e := err.(type) {
	case httpio.AppValidationError:
		return http.StatusBadRequest, httpio.ErrorsResponse{ErrorType: "validation_error", Details: httpio.AppValidationErrorDetails(e)}
	case validator.ValidationErrors:
		return http.StatusBadRequest, httpio.ErrorsResponse{ErrorType: "validation_error", Details: httpio.ValidationErrorDetails(e)}
	case httpio.InvalidJSONError:
		return http.StatusBadRequest, httpio.ErrorsResponse{ErrorType: "validation_error", Details: e.Message}
	case httpio.EmailAlreadyExistsError:
		return http.StatusBadRequest, httpio.ErrorsResponse{ErrorType: "validation_error", Details: "email already registered"}
	case httpio.InvalidVerificationTokenError:
		return http.StatusBadRequest, httpio.ErrorsResponse{ErrorType: "validation_error", Details: "invalid or expired verification token"}
	case httpio.RecordNotFoundError:
		return http.StatusNotFound, httpio.ErrorsResponse{ErrorType: "not_found", Details: "record not found"}
	case httpio.LoginError:
		return http.StatusUnauthorized, httpio.ErrorsResponse{ErrorType: "login_error", Details: "login or password is invalid"}
	case httpio.AuthHeaderMissingError:
		return authError("header 'Authorization' is missing")
	case httpio.JwtTokenExpiredError:
		return authError("auth token is expired")
	case httpio.InvalidAuthHeaderError:
		return authError("auth header is not in format 'Bearer token'")
	case httpio.UserNotFoundError:
		return authError("user associated with token does not exist")
	case httpio.ActionForbiddenError:
		return authError("user is unauthorized to perform this action")
	case httpio.InvalidJwtClaimsError:
		return authError("jwt claims are invalid")
	case httpio.JwtTokenParsingError:
		return authError(e.Error())
	case httpio.InvalidRefreshTokenError:
		return authError("invalid or expired refresh token")
	case httpio.SessionExpiredError:
		return authError("session has expired")
	case httpio.EmailVerificationRateLimitError:
		details := "too many registration attempts, please try again later"
		if e.BlockedUntil != nil {
			details = fmt.Sprintf("too many attempts, blocked until %s", *e.BlockedUntil)
		}
		return http.StatusTooManyRequests, httpio.ErrorsResponse{ErrorType: "rate_limit_error", Details: details}
	case httpio.TooManyRequestsError:
		return http.StatusTooManyRequests, httpio.ErrorsResponse{ErrorType: "rate_limit_error", Details: "too many requests, please try again later"}
	case httpio.EmailSendError:
		return http.StatusInternalServerError, httpio.ErrorsResponse{ErrorType: "email_error", Details: "failed to send email"}
	default:
		return http.StatusInternalServerError, httpio.ErrorsResponse{ErrorType: "internal_server_error", Details: "internal server error"}
	}
}
