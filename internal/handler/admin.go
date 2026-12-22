package handler

import (
	"net/http"
	"net/url"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/service"
)

type AdminHandler struct {
	dormSvc    *service.DormitoryService
	profileSvc *service.ProfileService
	notifSvc   *service.NotificationService
	renderer   *Renderer
}

func NewAdminHandler(dormSvc *service.DormitoryService, profileSvc *service.ProfileService, notifSvc *service.NotificationService, renderer *Renderer) *AdminHandler {
	return &AdminHandler{dormSvc: dormSvc, profileSvc: profileSvc, notifSvc: notifSvc, renderer: renderer}
}

type adminView struct {
	Tab           string
	Requests      []domain.DormitoryRequest
	RequestFilter string
	PendingCount  int64
	Dormitories   []domain.Dormitory
	Users         []domain.User
	UserQuery     string
}

func (h *AdminHandler) Panel(w http.ResponseWriter, r *http.Request) {
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "requests"
	}
	view := adminView{Tab: tab}
	var err error

	if view.PendingCount, err = h.dormSvc.PendingCount(r.Context(), currentUser(r)); err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}

	switch tab {
	case "dormitories":
		if view.Dormitories, err = h.dormSvc.List(r.Context()); err != nil {
			http.Error(w, publicErrorMessage(err), http.StatusInternalServerError)
			return
		}
	case "moderators":
		view.UserQuery = r.URL.Query().Get("q")
		if view.Users, err = h.profileSvc.ListUsers(r.Context(), currentUser(r), view.UserQuery); err != nil {
			http.Error(w, publicErrorMessage(err), statusForError(err))
			return
		}
	default:
		view.Tab = "requests"
		view.RequestFilter = r.URL.Query().Get("status")
		if view.RequestFilter == "" {
			view.RequestFilter = string(domain.RequestPending)
		}
		st := domain.RequestStatus(view.RequestFilter)
		var stPtr *domain.RequestStatus
		if st.IsValid() {
			stPtr = &st
		}
		if view.Requests, err = h.dormSvc.ListRequests(r.Context(), currentUser(r), stPtr); err != nil {
			http.Error(w, publicErrorMessage(err), statusForError(err))
			return
		}
	}

	base := h.renderer.Base(r, "Панель администратора", h.unread(r))
	base.ErrorMsg = r.URL.Query().Get("err")
	h.renderer.Page(w, r, "admin", base, view)
}

func (h *AdminHandler) ApproveRequest(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.dormSvc.ApproveRequest(r.Context(), currentUser(r), id, r.FormValue("admin_comment")); err != nil {
		h.redirectWithError(w, r, "requests", err)
		return
	}
	http.Redirect(w, r, "/admin?tab=requests&status=approved", http.StatusSeeOther)
}

func (h *AdminHandler) RejectRequest(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.dormSvc.RejectRequest(r.Context(), currentUser(r), id, r.FormValue("admin_comment")); err != nil {
		h.redirectWithError(w, r, "requests", err)
		return
	}
	http.Redirect(w, r, "/admin?tab=requests&status=rejected", http.StatusSeeOther)
}

func (h *AdminHandler) CreateDormitory(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseMultipartForm(12 << 20)
	photo, closeFn, err := readSinglePhoto(r, "photo", 10<<20)
	if err != nil {
		h.redirectWithError(w, r, "dormitories", domain.NewValidationError("photo", "не удалось прочитать фотографию"))
		return
	}
	defer closeFn()
	_, err = h.dormSvc.CreateDormitory(r.Context(), currentUser(r),
		r.FormValue("name"), r.FormValue("address"), r.FormValue("university"), photo)
	if err != nil {
		h.redirectWithError(w, r, "dormitories", err)
		return
	}
	http.Redirect(w, r, "/admin?tab=dormitories", http.StatusSeeOther)
}

func (h *AdminHandler) UpdateDormitory(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseMultipartForm(12 << 20)
	photo, closeFn, err := readSinglePhoto(r, "photo", 10<<20)
	if err != nil {
		h.redirectWithError(w, r, "dormitories", domain.NewValidationError("photo", "не удалось прочитать фотографию"))
		return
	}
	defer closeFn()
	err = h.dormSvc.UpdateDormitory(r.Context(), currentUser(r), id,
		r.FormValue("name"), r.FormValue("address"), r.FormValue("university"), photo)
	if err != nil {
		h.redirectWithError(w, r, "dormitories", err)
		return
	}
	http.Redirect(w, r, "/admin?tab=dormitories", http.StatusSeeOther)
}

func (h *AdminHandler) DeleteDormitory(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.dormSvc.DeleteDormitory(r.Context(), currentUser(r), id); err != nil {
		h.redirectWithError(w, r, "dormitories", err)
		return
	}
	http.Redirect(w, r, "/admin?tab=dormitories", http.StatusSeeOther)
}

func (h *AdminHandler) SetModerator(w http.ResponseWriter, r *http.Request) {
	targetID, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.profileSvc.SetModeratorRole(r.Context(), currentUser(r), targetID, r.FormValue("action") == "promote"); err != nil {
		h.redirectWithError(w, r, "moderators", err)
		return
	}
	http.Redirect(w, r, "/admin?tab=moderators", http.StatusSeeOther)
}

func (h *AdminHandler) redirectWithError(w http.ResponseWriter, r *http.Request, tab string, err error) {
	http.Redirect(w, r, "/admin?tab="+tab+"&err="+url.QueryEscape(publicErrorMessage(err)), http.StatusSeeOther)
}

func (h *AdminHandler) unread(r *http.Request) int64 {
	n, err := h.notifSvc.UnreadCount(r.Context(), currentUser(r))
	if err != nil {
		return 0
	}
	return n
}