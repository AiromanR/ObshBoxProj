package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"obshboxproj/internal/domain"
	"obshboxproj/internal/handler/middleware"
)

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.ErrValidation
	}
	return id, nil
}

func parseFloatPtr(raw string) (*float64, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, domain.NewValidationError("price", "цена должна быть числом")
	}
	return &v, nil
}

func parseIntPtr(raw string) *int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return nil
	}
	return &v
}

func parseInt64Ptr(raw string) *int64 {
	v, err := parseID(raw)
	if err != nil {
		return nil
	}
	return &v
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func statusForError(err error) int {
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrValidation), errors.Is(err, domain.ErrDuplicatePendingRequest), errors.Is(err, domain.ErrInvalidState):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func isAccessError(err error) bool {
	return errors.Is(err, domain.ErrForbidden) || errors.Is(err, domain.ErrUnauthorized) || errors.Is(err, domain.ErrNotFound)
}

func publicErrorMessage(err error) string {
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		return ve.Message
	}
	switch {
	case errors.Is(err, domain.ErrForbidden):
		return "У вас недостаточно прав для выполнения этого действия."
	case errors.Is(err, domain.ErrNotFound):
		return "Запись не найдена или была удалена."
	case errors.Is(err, domain.ErrDuplicatePendingRequest):
		return "Такая заявка на общежитие уже находится на рассмотрении у администратора."
	case errors.Is(err, domain.ErrInvalidState):
		return "Операция недопустима: состояние записи уже изменилось."
	case errors.Is(err, domain.ErrValidation):
		return "Проверьте правильность заполнения полей формы."
	default:
		return "Внутренняя ошибка сервера. Попробуйте повторить операцию позже."
	}
}

func currentUser(r *http.Request) *domain.User {
	return middleware.SessionUser(r.Context())
}

func chiURLParam(r *http.Request, key string) string {
	return chi.URLParam(r, key)
}

func defaultLanding(u *domain.User) string {
	if u != nil && u.DefaultDormitoryID != nil {
		return "/dormitories/" + strconv.FormatInt(*u.DefaultDormitoryID, 10)
	}
	return "/dormitories"
}

var setSessionCookieFn = middleware.SetSessionCookie

func safeReturnTo(raw string) string {
	if raw == "" || len(raw) > 200 || raw[0] != '/' || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\\r\n") {
		return "/"
	}
	return raw
}

func extractCallbackParams(r *http.Request) (code, state, deviceID string) {
	q := r.URL.Query()
	code, state, deviceID = q.Get("code"), q.Get("state"), q.Get("device_id")
	if raw := q.Get("payload"); raw != "" && code == "" {
		if decoded, err := url.QueryUnescape(raw); err == nil {
			raw = decoded
		}
		var p struct {
			Code     string `json:"code"`
			State    string `json:"state"`
			DeviceID string `json:"device_id"`
		}
		if json.Unmarshal([]byte(raw), &p) == nil {
			code, state, deviceID = p.Code, p.State, p.DeviceID
		}
	}
	return code, state, deviceID
}