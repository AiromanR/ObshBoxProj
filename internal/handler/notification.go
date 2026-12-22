package handler

import (
	"net/http"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/handler/middleware"
	"obshboxproj/internal/service"
)

type NotificationHandler struct {
	notifSvc *service.NotificationService
	renderer *Renderer
}

func NewNotificationHandler(notifSvc *service.NotificationService, renderer *Renderer) *NotificationHandler {
	return &NotificationHandler{notifSvc: notifSvc, renderer: renderer}
}

type notificationsView struct {
	Items       []domain.Notification
	UnreadCount int64
	CSRFToken   string
}

func (h *NotificationHandler) Dropdown(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	items, err := h.notifSvc.List(r.Context(), u, 8)
	if err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	unread, _ := h.notifSvc.UnreadCount(r.Context(), u)
	h.renderer.Partial(w, r, "notification_dropdown", notificationsView{
		Items:       items,
		UnreadCount: unread,
		CSRFToken:   middleware.CSRFToken(r.Context()),
	})
}

func (h *NotificationHandler) Page(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	items, err := h.notifSvc.List(r.Context(), u, 50)
	if err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	unread, _ := h.notifSvc.UnreadCount(r.Context(), u)
	base := h.renderer.Base(r, "Уведомления", unread)
	h.renderer.Page(w, r, "notifications", base, notificationsView{
		Items:       items,
		UnreadCount: unread,
		CSRFToken:   middleware.CSRFToken(r.Context()),
	})
}

func (h *NotificationHandler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := h.notifSvc.MarkAllRead(r.Context(), u); err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	if isHTMX(r) {
		if r.Header.Get("HX-Target") == "notif-panel" {
			items, err := h.notifSvc.List(r.Context(), u, 8)
			if err != nil {
				http.Error(w, publicErrorMessage(err), statusForError(err))
				return
			}
			h.renderer.Partial(w, r, "notification_dropdown", notificationsView{
				Items:       items,
				UnreadCount: 0,
				CSRFToken:   middleware.CSRFToken(r.Context()),
			})
			h.renderer.Partial(w, r, "notification_badge_oob", notificationsView{UnreadCount: 0})
			return
		}
		w.Header().Set("HX-Redirect", "/notifications")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/notifications", http.StatusSeeOther)
}