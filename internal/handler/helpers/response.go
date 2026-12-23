package helpers

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"

	"github.com/mailru/easyjson"
	"net/http"
	"strings"
	"time"

	"kvmm/internal/domain"
	"kvmm/internal/logging"

	"go.uber.org/zap"
)

const sessionCookieName = "session_id"

// CookieSettings содержит настройки cookie сессии
type CookieSettings struct {
	Secure   bool
	SameSite string
}

// SessionCookie возвращает значение cookie сессии из запроса
func SessionCookie(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// SetSessionCookie устанавливает cookie сессии
func SetSessionCookie(w http.ResponseWriter, session string, settings ...CookieSettings) {
	cookieSettings := cookieSettings(settings)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    session,
		Path:     "/",
		MaxAge:   int((30 * 24 * time.Hour) / time.Second),
		HttpOnly: true,
		Secure:   cookieSettings.Secure,
		SameSite: cookieSameSite(cookieSettings.SameSite),
	})
}

// DeleteSessionCookie удаляет cookie сессии
func DeleteSessionCookie(w http.ResponseWriter, settings ...CookieSettings) {
	cookieSettings := cookieSettings(settings)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   cookieSettings.Secure,
		SameSite: cookieSameSite(cookieSettings.SameSite),
	})
}

// cookieSettings возвращает настройки cookie или безопасные значения по умолчанию.
func cookieSettings(settings []CookieSettings) CookieSettings {
	if len(settings) == 0 {
		return CookieSettings{SameSite: "lax"}
	}
	return settings[0]
}

// cookieSameSite преобразует текстовый режим SameSite в значение net/http.
func cookieSameSite(value string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}

// writeJSON сериализует значение и отправляет JSON-ответ с указанным статусом
func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if value, ok := value.(easyjson.Marshaler); ok {
		_, err := easyjson.MarshalToWriter(value, w)
		if err == nil {
			_, err = w.Write([]byte("\n"))
		}
		if err != nil {
			logging.Logger().Error("json response encoding failed", zap.Error(err))
		}
		return
	}
	if err := json.NewEncoder(w).Encode(value); err != nil {
		logging.Logger().Error("json response encoding failed", zap.Error(err))
	}
}

// writeError отправляет клиенту ошибку в едином формате
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, domain.ErrorResponse{Code: code, Message: message})
}

// WriteInternalError записывает внутреннюю ошибку и возвращает ответ 500
func WriteInternalError(w http.ResponseWriter, component string, err error) {
	logger := logging.Logger()
	if requestIDWriter, ok := w.(interface{ RequestID() string }); ok {
		if requestID := requestIDWriter.RequestID(); requestID != "" {
			logger = logger.With(zap.String("request_id", requestID))
		}
	}
	logger.Error("internal request error",
		zap.String("component", component),
		zap.Error(err),
	)
	WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
}

// decodeJSON читает JSON из тела запроса с ограничением размера и проверяет его структуру
func DecodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	defer r.Body.Close()
	body := http.MaxBytesReader(w, r.Body, maxBodySize)
	if target, ok := target.(easyjson.Unmarshaler); ok {
		data, err := io.ReadAll(body)
		if err != nil {
			return err
		}
		if err := rejectUnknownEasyJSONFields(data, target); err != nil {
			return err
		}
		if err := easyjson.Unmarshal(data, target); err != nil {
			return err
		}
		return validate.Struct(target)
	}
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return validate.Struct(target)
}

// rejectUnknownEasyJSONFields сохраняет строгую проверку даже для полей со значением null.
func rejectUnknownEasyJSONFields(data []byte, target easyjson.Unmarshaler) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	typ := reflect.TypeOf(target)
	if typ.Kind() != reflect.Pointer || typ.Elem().Kind() != reflect.Struct {
		return nil
	}
	typ = typ.Elem()
	for name := range fields {
		found := false
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if !field.IsExported() {
				continue
			}
			tag := strings.Split(field.Tag.Get("json"), ",")[0]
			if tag == "-" {
				continue
			}
			if tag == "" {
				tag = field.Name
			}
			if tag == name {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("json: unknown field %q", name)
		}
	}
	return nil
}
