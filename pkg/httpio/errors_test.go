package httpio

import (
	"errors"
	"testing"
)

func TestEmailSendErrorKeepsCause(t *testing.T) {
	cause := errors.New("[ERROR]: API key is invalid")
	var err error = EmailSendError{OriginalError: cause}

	if err.Error() != "sending email: [ERROR]: API key is invalid" {
		t.Fatalf("unexpected message %q", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Fatal("expected the cause to be unwrapped")
	}
	if _, ok := err.(EmailSendError); !ok {
		t.Fatal("expected the error to stay an EmailSendError")
	}
}
