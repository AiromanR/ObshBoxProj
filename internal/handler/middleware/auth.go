package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/service"
)

const SessionCookieName = "obshbox_session"

type ctxKey int

const (
	userKey ctxKey = iota
	csrfKey
)

func SessionUser(ctx context.Context) *domain.User {
	u, _ := ctx.Value(userKey).(*domain.User)
	return u
}

func CSRFToken(ctx context.Context) string {
	v, _ := ctx.Value(csrfKey).(string)
	return v
}

func Auth(authSvc *service.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			claims, err := authSvc.ParseSession(cookie.Value)
			if err != nil {
				clearSessionCookie(w)
				next.ServeHTTP(w, r)
				return
			}
			user, err := authSvc.LoadUser(r.Context(), claims.UserID)
			if err != nil {
				clearSessionCookie(w)
				next.ServeHTTP(w, r)
				return
			}
			ctx := context.WithValue(r.Context(), userKey, user)
			ctx = context.WithValue(ctx, csrfKey, claims.CSRF)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			expected := CSRFToken(r.Context())
			if expected != "" {
				got := r.Header.Get("X-CSRF-Token")
				if got == "" {
					if err := r.ParseMultipartForm(8 << 20); err == nil {
						got = r.FormValue("_csrf")
					} else {
						_ = r.ParseForm()
						got = r.FormValue("_csrf")
					}
				}
				if subtle.ConstantTimeCompare([]byte(expected), []byte(got)) != 1 {
					http.Error(w, "Ошибка проверки CSRF-токена. Обновите страницу и повторите запрос.", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if SessionUser(r.Context()) == nil {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			loginURL := "/login?return_to=" + url.QueryEscape(r.URL.RequestURI())
			http.Redirect(w, r, loginURL, http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := SessionUser(r.Context())
		if u == nil {
			RequireAuth(next).ServeHTTP(w, r)
			return
		}
		if u.Role != domain.RoleAdmin {
			http.Error(w, "Доступ запрещён: панель доступна только администратору.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func SetSessionCookie(w http.ResponseWriter, token string, maxAge int, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
