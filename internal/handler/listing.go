package handler

import (
	"net/http"
	"strconv"
	"strings"

	"obshboxproj/internal/config"
	"obshboxproj/internal/domain"
	"obshboxproj/internal/service"
)

type ListingHandler struct {
	cfg        *config.Config
	listingSvc *service.ListingService
	dormSvc    *service.DormitoryService
	notifSvc   *service.NotificationService
	renderer   *Renderer
}

func NewListingHandler(cfg *config.Config, listingSvc *service.ListingService, dormSvc *service.DormitoryService, notifSvc *service.NotificationService, renderer *Renderer) *ListingHandler {
	return &ListingHandler{cfg: cfg, listingSvc: listingSvc, dormSvc: dormSvc, notifSvc: notifSvc, renderer: renderer}
}

type listingDetailView struct {
	Listing      *domain.Listing
	CanEdit      bool
	CanModerate  bool
	IsStaffOther bool
	VKProfileURL string
}

type listingFormView struct {
	IsEdit            bool
	ListingID         int64
	Current           *domain.Listing
	Categories        []domain.Category
	Dormitories       []domain.Dormitory
	Form              listingFormValues
	SelectedDormLabel string
	FieldErrors       map[string]string
}

type listingFormValues struct {
	Title       string
	Description string
	DormitoryID string
	CategoryID  string
	DealType    string
	Price       string
}

func (h *ListingHandler) Show(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	l, err := h.listingSvc.GetDetails(r.Context(), u, id)
	if err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	view := listingDetailView{
		Listing:     l,
		CanEdit:     u != nil && u.ID == l.AuthorID,
		CanModerate: u != nil && (u.ID == l.AuthorID || u.Role.IsStaff()),
	}
	if u != nil && u.Role.IsStaff() && u.ID != l.AuthorID {
		view.IsStaffOther = true
	}
	if u != nil && l.Status == domain.StatusActive {
		view.VKProfileURL = "https://vk.com/id" + strconv.FormatInt(l.AuthorVKID, 10)
	}
	base := h.renderer.Base(r, l.Title, h.unread(r))
	h.renderer.Page(w, r, "listing", base, view)
}

func (h *ListingHandler) NewForm(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	vals := listingFormValues{DealType: string(domain.DealSale)}
	if d := dormParam(r, u); d != "" {
		vals.DormitoryID = d
	}
	h.renderListingForm(w, r, false, 0, nil, vals, "")
}

func (h *ListingHandler) Create(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUploadBytes*int64(h.cfg.MaxPhotos)+(1<<20))
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(h.cfg.MaxUploadBytes * int64(h.cfg.MaxPhotos)); err != nil {
			h.renderFormError(w, r, "Размер формы превышает допустимый лимит или форма повреждена.", listingFormValues{})
			return
		}
	} else if err := r.ParseForm(); err != nil {
		h.renderFormError(w, r, "Некорректные данные формы.", listingFormValues{})
		return
	}
	vals := readListingForm(r)
	photos, closers, err := readMultipartPhotos(r, h.cfg.MaxUploadBytes)
	defer closeAll(closers)
	if err != nil {
		h.renderFormError(w, r, "Не удалось прочитать загруженные файлы.", vals)
		return
	}
	in, err := vals.toInput()
	if err != nil {
		h.renderFormError(w, r, publicErrorMessage(err), vals)
		return
	}
	id, err := h.listingSvc.Create(r.Context(), u, in, photos)
	if err != nil {
		if isAccessError(err) {
			http.Error(w, publicErrorMessage(err), statusForError(err))
			return
		}
		h.renderFormError(w, r, publicErrorMessage(err), vals)
		return
	}
	http.Redirect(w, r, "/listings/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (h *ListingHandler) EditForm(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	l, err := h.listingSvc.GetDetails(r.Context(), u, id)
	if err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	if u == nil || l.AuthorID != u.ID {
		http.Error(w, publicErrorMessage(domain.ErrForbidden), http.StatusForbidden)
		return
	}
	h.renderListingForm(w, r, true, l.ID, l, valuesFromListing(l), "")
}

func (h *ListingHandler) Update(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUploadBytes*int64(h.cfg.MaxPhotos)+(1<<20))
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(h.cfg.MaxUploadBytes * int64(h.cfg.MaxPhotos)); err != nil {
			current, _ := h.listingSvc.GetDetails(r.Context(), u, id)
			h.renderListingForm(w, r, true, id, current, listingFormValues{}, "Размер формы превышает допустимый лимит или форма повреждена.")
			return
		}
	} else if err := r.ParseForm(); err != nil {
		current, _ := h.listingSvc.GetDetails(r.Context(), u, id)
		h.renderListingForm(w, r, true, id, current, listingFormValues{}, "Некорректные данные формы.")
		return
	}
	vals := readListingForm(r)
	photos, closers, err := readMultipartPhotos(r, h.cfg.MaxUploadBytes)
	defer closeAll(closers)
	if err != nil {
		current, _ := h.listingSvc.GetDetails(r.Context(), u, id)
		h.renderListingForm(w, r, true, id, current, vals, "Не удалось прочитать загруженные файлы.")
		return
	}
	in, err := vals.toInput()
	if err != nil {
		current, _ := h.listingSvc.GetDetails(r.Context(), u, id)
		h.renderListingForm(w, r, true, id, current, vals, publicErrorMessage(err))
		return
	}
	if err := h.listingSvc.Update(r.Context(), u, id, in, photos); err != nil {
		if isAccessError(err) {
			http.Error(w, publicErrorMessage(err), statusForError(err))
			return
		}
		current, _ := h.listingSvc.GetDetails(r.Context(), u, id)
		h.renderListingForm(w, r, true, id, current, vals, publicErrorMessage(err))
		return
	}
	http.Redirect(w, r, "/listings/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (h *ListingHandler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	newStatus := domain.ListingStatus(r.FormValue("status"))
	if err := h.listingSvc.ChangeStatus(r.Context(), u, id, newStatus); err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", "/listings/"+strconv.FormatInt(id, 10))
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/listings/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (h *ListingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, err := parseID(chiURLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.listingSvc.Delete(r.Context(), u, id); err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", "/")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *ListingHandler) DeletePhoto(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	listingID, err1 := parseID(chiURLParam(r, "id"))
	photoID, err2 := parseID(chiURLParam(r, "photoID"))
	if err1 != nil || err2 != nil {
		http.NotFound(w, r)
		return
	}
	if err := h.listingSvc.DeletePhoto(r.Context(), u, listingID, photoID); err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	http.Redirect(w, r, "/listings/"+strconv.FormatInt(listingID, 10)+"/edit", http.StatusSeeOther)
}

func (h *ListingHandler) formRefs(r *http.Request) ([]domain.Category, []domain.Dormitory, error) {
	cats, err := h.listingSvc.Categories(r.Context())
	if err != nil {
		return nil, nil, err
	}
	dorms, err := h.dormSvc.Search(r.Context(), "")
	return cats, dorms, err
}

func (h *ListingHandler) renderFormError(w http.ResponseWriter, r *http.Request, msg string, vals listingFormValues) {
	h.renderListingForm(w, r, false, 0, nil, vals, msg)
}

func (h *ListingHandler) renderListingForm(w http.ResponseWriter, r *http.Request, isEdit bool, id int64, current *domain.Listing, vals listingFormValues, errMsg string) {
	cats, dorms, err := h.formRefs(r)
	if err != nil {
		http.Error(w, publicErrorMessage(err), http.StatusInternalServerError)
		return
	}
	title := "Новое объявление"
	if isEdit {
		title = "Редактирование объявления"
	}
	base := h.renderer.Base(r, title, h.unread(r))
	base.ErrorMsg = errMsg
	h.renderer.Page(w, r, "listing_form", base, listingFormView{
		IsEdit:            isEdit,
		ListingID:         id,
		Current:           current,
		Categories:        cats,
		Dormitories:       dorms,
		Form:              vals,
		SelectedDormLabel: findDormLabel(dorms, vals.DormitoryID),
	})
}

func findDormLabel(dorms []domain.Dormitory, rawID string) string {
	id, err := parseID(rawID)
	if err != nil {
		return ""
	}
	for _, d := range dorms {
		if d.ID == id {
			return d.Address + " · " + d.Name
		}
	}
	return ""
}

func readListingForm(r *http.Request) listingFormValues {
	dormID := r.FormValue("dormitory_id")
	if dormID == "" {
		dormID = r.FormValue("dormitory_id_fallback")
	}
	return listingFormValues{
		Title:       r.FormValue("title"),
		Description: r.FormValue("description"),
		DormitoryID: dormID,
		CategoryID:  r.FormValue("category_id"),
		DealType:    r.FormValue("deal_type"),
		Price:       r.FormValue("price"),
	}
}

func (v listingFormValues) toInput() (domain.ListingInput, error) {
	dormID, err := parseID(v.DormitoryID)
	if err != nil {
		return domain.ListingInput{}, domain.NewValidationError("dormitory_id", "выберите общежитие")
	}
	catID, err := parseID(v.CategoryID)
	if err != nil {
		return domain.ListingInput{}, domain.NewValidationError("category_id", "выберите категорию")
	}
	price, err := parseFloatPtr(v.Price)
	if err != nil {
		return domain.ListingInput{}, err
	}
	return domain.ListingInput{
		DormitoryID: dormID,
		CategoryID:  int(catID),
		Title:       v.Title,
		Description: v.Description,
		DealType:    domain.DealType(v.DealType),
		Price:       price,
	}, nil
}

func valuesFromListing(l *domain.Listing) listingFormValues {
	return listingFormValues{
		Title:       l.Title,
		Description: l.Description,
		DormitoryID: strconv.FormatInt(l.DormitoryID, 10),
		CategoryID:  strconv.Itoa(l.CategoryID),
		DealType:    string(l.DealType),
		Price:       priceVal(l.Price),
	}
}

func priceVal(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}

func dormParam(r *http.Request, u *domain.User) string {
	if raw := r.URL.Query().Get("dormitory_id"); raw != "" {
		return raw
	}
	if u != nil && u.DefaultDormitoryID != nil {
		return strconv.FormatInt(*u.DefaultDormitoryID, 10)
	}
	return ""
}

func (h *ListingHandler) unread(r *http.Request) int64 {
	n, err := h.notifSvc.UnreadCount(r.Context(), currentUser(r))
	if err != nil {
		return 0
	}
	return n
}