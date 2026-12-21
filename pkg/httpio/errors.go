package httpio

type AppError struct {
	Message string
}

func (e AppError) Error() string {
	return e.Message
}

type LoginError struct {
	AppError
}

type RecordNotFoundError struct {
	AppError
}

type AuthHeaderMissingError struct {
	AppError
}

type JwtTokenExpiredError struct {
	AppError
}

type InvalidAuthHeaderError struct {
	AppError
}

type UserNotFoundError struct {
	AppError
}

type ActionForbiddenError struct {
	AppError
}

type InvalidJwtClaimsError struct {
	AppError
}

type JwtTokenParsingError struct {
	AppError
}

type AppValidationError struct {
	AppError
	FieldPath string
}

type InvalidJSONError struct {
	AppError
}

type EmailAlreadyExistsError struct {
	AppError
}

type EmailVerificationRateLimitError struct {
	AppError
	BlockedUntil *string
}

type TooManyRequestsError struct {
	AppError
}

type InvalidVerificationTokenError struct {
	AppError
}

type EmailSendError struct {
	AppError
	OriginalError error
}

func (e EmailSendError) Error() string {
	if e.OriginalError == nil {
		return "sending email failed"
	}
	return "sending email: " + e.OriginalError.Error()
}

func (e EmailSendError) Unwrap() error {
	return e.OriginalError
}

type InvalidRefreshTokenError struct {
	AppError
}

type SessionExpiredError struct {
	AppError
}
