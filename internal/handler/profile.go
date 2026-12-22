package handler

import (
	"net/http"
	"strconv"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/service"
)

type ProfileHandler struct {
	profileSvc *service.ProfileService
	dormSvc    *service.DormitoryService
	notifSvc   *service.NotificationService
	renderer   *Renderer
}

func NewProfileHandler(profileSvc *service.ProfileService, dormSvc *service.DormitoryService, notifSvc *service.NotificationService, renderer *Renderer) *ProfileHandler {
	return &ProfileHandler{profileSvc: profileSvc, dormSvc: dormSvc, notifSvc: notifSvc, renderer: renderer}
}

type profileView struct {
	Dormitories       []domain.Dormitory
	MyListings        *domain.ListingPage
	SelectedDormID    string
	SelectedDormLabel string
	Notice            string
}

func (h *ProfileHandler) Show(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	listings, err := h.profileSvc.MyListings(r.Context(), u, page)
	if err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	dorms, err := h.dormSvc.Search(r.Context(), "")
	if err != nil {
		http.Error(w, publicErrorMessage(err), http.StatusInternalServerError)
		return
	}
	h.renderProfile(w, r, u, dorms, listings, "")
}

func (h *ProfileHandler) renderProfile(w http.ResponseWriter, r *http.Request, u *domain.User, dorms []domain.Dormitory, listings *domain.ListingPage, errMsg string) {
	base := h.renderer.Base(r, "Профиль", h.unread(r))
	base.ErrorMsg = errMsg
	selectedID, selectedLabel := "", ""
	if u.DefaultDormitoryID != nil {
		selectedID = strconv.FormatInt(*u.DefaultDormitoryID, 10)
		selectedLabel = findDormLabel(dorms, selectedID)
		if selectedLabel == "" {
			if d, err := h.dormSvc.Get(r.Context(), *u.DefaultDormitoryID); err == nil {
				selectedLabel = d.Address + " · " + d.Name
			}
		}
	}
	h.renderer.Page(w, r, "profile", base, profileView{
		Dormitories:       dorms,
		MyListings:        listings,
		SelectedDormID:    selectedID,
		SelectedDormLabel: selectedLabel,
		Notice:            r.URL.Query().Get("notice"),
	})
}

func (h *ProfileHandler) UpdateName(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := h.profileSvc.UpdateName(r.Context(), u, r.FormValue("full_name")); err != nil {
		dorms, _ := h.dormSvc.Search(r.Context(), "")
		listings, _ := h.profileSvc.MyListings(r.Context(), u, 1)
		h.renderProfile(w, r, u, dorms, listings, publicErrorMessage(err))
		return
	}
	http.Redirect(w, r, "/profile?notice=name_saved", http.StatusSeeOther)
}

func (h *ProfileHandler) SetDormitory(w http.ResponseWriter, r *http.Request) {
	raw := r.FormValue("dormitory_id")
	if raw == "" {
		raw = r.FormValue("dormitory_id_fallback")
	}
	dormID := parseInt64Ptr(raw)
	if err := h.dormSvc.SetDefaultDormitory(r.Context(), currentUser(r), dormID); err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	http.Redirect(w, r, "/profile?notice=dorm_saved", http.StatusSeeOther)
}

func (h *ProfileHandler) unread(r *http.Request) int64 {
	n, err := h.notifSvc.UnreadCount(r.Context(), currentUser(r))
	if err != nil {
		return 0
	}
	return n
}