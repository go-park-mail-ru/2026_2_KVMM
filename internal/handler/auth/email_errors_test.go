package auth

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	authusecase "kvmm/internal/usecase/auth"
)

func TestEmailErrors(t *testing.T) {
	h := &AuthHandler{}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{{authusecase.ErrConflict, 409, "already_exists"}, {authusecase.ErrInvalidEmailCode, 422, "invalid_code_or_request"}, {authusecase.ErrInvalidCredentials, 422, "invalid_code_or_request"}, {authusecase.ErrUnauthorized, 401, "unauthorized"}, {authusecase.ErrInvalidCSRF, 403, "csrf_failed"}, {authusecase.ErrEmailDelivery, 503, "email_delivery_failed"}, {errors.New("private details"), 500, "internal_error"}} {
		w := httptest.NewRecorder()
		h.writeEmailError(w, tc.err, 422)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) || strings.Contains(w.Body.String(), "private details") {
			t.Fatalf("err=%v status=%d body=%s", tc.err, w.Code, w.Body.String())
		}
	}
}
