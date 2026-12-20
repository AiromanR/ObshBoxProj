package handler

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"obshboxproj/internal/config"
	"obshboxproj/internal/domain"
	"obshboxproj/internal/service"
)

type AuthHandler struct {
	cfg        *config.Config
	authSvc    *service.AuthService
	notifSvc   *service.NotificationService
	profileSvc *service.ProfileService
	renderer   *Renderer
}

func NewAuthHandler(cfg *config.Config, authSvc *service.AuthService, notifSvc *service.NotificationService, profileSvc *service.ProfileService, renderer *Renderer) *AuthHandler {
	return &AuthHandler{cfg: cfg, authSvc: authSvc, notifSvc: notifSvc, profileSvc: profileSvc, renderer: renderer}
}

type loginView struct {
	VKEnabled    bool
	DevEnabled   bool
	ReturnTo     string
	DevUsersNote string
	DevUsers     []domain.User
}

func (h *AuthHandler) ShowLogin(w http.ResponseWriter, r *http.Request) {
	if u := currentUser(r); u != nil {
		http.Redirect(w, r, defaultLanding(u), http.StatusSeeOther)
		return
	}
	base := h.renderer.Base(r, "Вход", 0)
	if r.URL.Query().Get("error") == "oauth" {
		base.ErrorMsg = "Не удалось завершить вход через VK ID. Проверьте настройки приложения или повторите попытку."
	}
	if r.URL.Query().Get("error") == "csrf" {
		base.ErrorMsg = "Сессия устарела. Попробуйте войти ещё раз."
	}
	view := loginView{
		VKEnabled:    h.authSvc.VKConfigured(),
		DevEnabled:   h.authSvc.DevAuthEnabled(),
		ReturnTo:     safeReturnTo(r.URL.Query().Get("return_to")),
		DevUsersNote: "Режим разработки: выберите тестовую учётную запись. Данные берутся из миграции 00003_seed.sql.",
	}
	if view.DevEnabled {
		for _, id := range []int64{1, 2, 3, 4} {
			if u, err := h.authSvc.LoadUser(r.Context(), id); err == nil {
				view.DevUsers = append(view.DevUsers, *u)
			}
		}
	}
	h.renderer.Page(w, r, "login", base, view)
}

func (h *AuthHandler) StartVK(w http.ResponseWriter, r *http.Request) {
	if !h.authSvc.VKConfigured() {
		http.Error(w, "VK ID не настроен. Используйте DEV_AUTH_ENABLED=true для локальной проверки.", http.StatusServiceUnavailable)
		return
	}
	authURL, err := h.authSvc.StartVKLogin(r.Context(), safeReturnTo(r.URL.Query().Get("return_to")))
	if err != nil {
		http.Error(w, "Не удалось начать авторизацию VK ID.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, authURL, http.StatusSeeOther)
}

func (h *AuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	code, state, deviceID := extractCallbackParams(r)
	token, user, returnTo, err := h.authSvc.CompleteVKLogin(r.Context(), code, state, deviceID)
	if err != nil {
		log.Printf("ошибка входа VK ID: %v", err)
		http.Redirect(w, r, "/login?error=oauth", http.StatusSeeOther)
		return
	}
	h.setCookie(w, token)
	if user.DefaultDormitoryID == nil && returnTo == "/" {
		returnTo = "/dormitories"
	}
	http.Redirect(w, r, returnTo, http.StatusSeeOther)
}

func (h *AuthHandler) DevLogin(w http.ResponseWriter, r *http.Request) {
	if !h.authSvc.DevAuthEnabled() {
		http.Error(w, "Режим локального входа отключён.", http.StatusForbidden)
		return
	}
	userID, err := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
	if err != nil {
		http.Error(w, "Некорректный идентификатор пользователя.", http.StatusBadRequest)
		return
	}
	token, _, err := h.authSvc.DevLogin(r.Context(), userID)
	if err != nil {
		http.Error(w, "Не удалось войти под тестовым пользователем.", http.StatusForbidden)
		return
	}
	h.setCookie(w, token)
	http.Redirect(w, r, safeReturnTo(r.FormValue("return_to")), http.StatusSeeOther)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.clearCookie(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *AuthHandler) setCookie(w http.ResponseWriter, token string) {
	maxAge := int(h.cfg.SessionTTL / time.Second)
	setSessionCookieFn(w, token, maxAge, h.cfg.CookieSecure)
}

func (h *AuthHandler) clearCookie(w http.ResponseWriter) {
	setSessionCookieFn(w, "", -1, h.cfg.CookieSecure)
}