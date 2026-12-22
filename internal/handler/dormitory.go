package handler

import (
	"net/http"
	"strconv"
	"strings"

	"obshboxproj/internal/config"
	"obshboxproj/internal/domain"
	"obshboxproj/internal/handler/middleware"
	"obshboxproj/internal/service"
)

type DormitoryHandler struct {
	cfg        *config.Config
	dormSvc    *service.DormitoryService
	listingSvc *service.ListingService
	notifSvc   *service.NotificationService
	renderer   *Renderer
	maxUpload  int64
}

func NewDormitoryHandler(cfg *config.Config, dormSvc *service.DormitoryService, listingSvc *service.ListingService, notifSvc *service.NotificationService, renderer *Renderer, maxUpload int64) *DormitoryHandler {
	return &DormitoryHandler{cfg: cfg, dormSvc: dormSvc, listingSvc: listingSvc, notifSvc: notifSvc, renderer: renderer, maxUpload: maxUpload}
}

type feedView struct {
	CurrentDorm   *domain.Dormitory
	Dormitories   []domain.Dormitory
	Categories    []domain.Category
	Filter        filterForm
	Result        *domain.ListingPage
	ShowDormPopup bool
	ActiveDormID  *int64
	IsAllDorms    bool
}

type filterForm struct {
	Query      string
	CategoryID string
	DealType   string
	MinPrice   string
	MaxPrice   string
	Sort       string
	Page       string
}

type dormListView struct {
	Dormitories []domain.Dormitory
	Query       string
	User        *domain.User
	CSRFToken   string
}

type dormRequestView struct {
	Form domain.DormitoryRequestInput
}

type dormOptionsView struct {
	Items []domain.Dormitory
}

func (h *DormitoryHandler) Home(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u != nil && u.DefaultDormitoryID != nil {
		http.Redirect(w, r, "/dormitories/"+strconv.FormatInt(*u.DefaultDormitoryID, 10), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/dormitories", http.StatusSeeOther)
}

func (h *DormitoryHandler) List(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	dorms, err := h.dormSvc.SearchCatalog(r.Context(), query)
	if err != nil {
		http.Error(w, publicErrorMessage(err), http.StatusInternalServerError)
		return
	}
	view := dormListView{
		Dormitories: dorms,
		Query:       query,
		User:        currentUser(r),
		CSRFToken:   middleware.CSRFToken(r.Context()),
	}
	if isHTMX(r) {
		h.renderer.Partial(w, r, "dorm_grid", view)
		return
	}
	base := h.renderer.Base(r, "Все общежития", h.unread(r))
	h.renderer.Page(w, r, "dormitories", base, view)
}

func (h *DormitoryHandler) Feed(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var dormID *int64
	var current *domain.Dormitory

	if rawID := chiURLParam(r, "id"); rawID != "all" {
		id, err := parseID(rawID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		dorm, err := h.dormSvc.Get(r.Context(), id)
		if err != nil {
			http.Error(w, publicErrorMessage(err), http.StatusNotFound)
			return
		}
		dormID = &id
		current = dorm
	}

	q := r.URL.Query()
	ff := filterForm{
		Query:      strings.TrimSpace(q.Get("q")),
		CategoryID: q.Get("category_id"),
		DealType:   q.Get("deal_type"),
		MinPrice:   q.Get("min_price"),
		MaxPrice:   q.Get("max_price"),
		Sort:       q.Get("sort"),
		Page:       q.Get("page"),
	}
	if ff.Sort == "" {
		ff.Sort = string(domain.SortNewest)
	}
	minP, maxP := parseOptionalPriceQuiet(ff.MinPrice), parseOptionalPriceQuiet(ff.MaxPrice)
	dealType := domain.DealType(ff.DealType)
	var dealPtr *domain.DealType
	if dealType.IsValid() {
		dealPtr = &dealType
	}
	page, _ := strconv.Atoi(ff.Page)

	result, err := h.listingSvc.ListFeed(r.Context(), domain.ListingFilter{
		DormitoryID: dormID,
		Query:       ff.Query,
		CategoryID:  parseIntPtr(ff.CategoryID),
		DealType:    dealPtr,
		MinPrice:    minP,
		MaxPrice:    maxP,
		Sort:        domain.SortOrder(ff.Sort),
		Page:        page,
		PerPage:     12,
	})
	if err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	cats, err := h.listingSvc.Categories(r.Context())
	if err != nil {
		http.Error(w, publicErrorMessage(err), http.StatusInternalServerError)
		return
	}
	dorms, err := h.dormSvc.List(r.Context())
	if err != nil {
		http.Error(w, publicErrorMessage(err), http.StatusInternalServerError)
		return
	}

	view := feedView{
		CurrentDorm:   current,
		Dormitories:   dorms,
		Categories:    cats,
		Filter:        ff,
		Result:        result,
		ActiveDormID:  dormID,
		IsAllDorms:    dormID == nil,
		ShowDormPopup: u != nil && u.DefaultDormitoryID == nil && !u.DormPopupShown,
	}

	if isHTMX(r) {
		h.renderer.Partial(w, r, "feed_results", view)
		return
	}
	base := h.renderer.Base(r, feedTitle(current), h.unread(r))
	h.renderer.Page(w, r, "feed", base, view)
}

func (h *DormitoryHandler) AckPopup(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	var dormID *int64
	if raw := r.FormValue("dormitory_id"); raw != "" && raw != "skip" {
		id, err := parseID(raw)
		if err != nil {
			http.Error(w, "Некорректное общежитие.", http.StatusBadRequest)
			return
		}
		dormID = &id
	}
	if err := h.dormSvc.AckDormPopup(r.Context(), u, dormID); err != nil {
		http.Error(w, publicErrorMessage(err), statusForError(err))
		return
	}
	if dormID != nil {
		http.Redirect(w, r, "/dormitories/"+strconv.FormatInt(*dormID, 10), http.StatusSeeOther)
		return
	}
	//http.Redirect(w, r, "/dormitories", http.StatusSeeOther)
}

func (h *DormitoryHandler) ShowRequestForm(w http.ResponseWriter, r *http.Request) {
	base := h.renderer.Base(r, "Заявка на добавление общежития", h.unread(r))
	h.renderer.Page(w, r, "dorm_request", base, dormRequestView{})
}

func (h *DormitoryHandler) SubmitRequest(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUploadBytes+(1<<20))
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(h.cfg.MaxUploadBytes); err != nil {
			h.renderDormRequestError(w, r, "Размер формы превышает допустимый лимит.", domain.DormitoryRequestInput{})
			return
		}
	} else if err := r.ParseForm(); err != nil {
		h.renderDormRequestError(w, r, "Некорректные данные формы.", domain.DormitoryRequestInput{})
		return
	}
	in := domain.DormitoryRequestInput{
		Name:       r.FormValue("name"),
		Address:    r.FormValue("address"),
		University: r.FormValue("university"),
	}
	photo, closePhoto, err := readSinglePhoto(r, "photo", h.cfg.MaxUploadBytes)
	if err != nil {
		h.renderDormRequestError(w, r, "Не удалось прочитать файл фотографии.", in)
		return
	}
	defer closePhoto()
	if _, err := h.dormSvc.SubmitRequest(r.Context(), u, in, photo); err != nil {
		h.renderDormRequestError(w, r, publicErrorMessage(err), in)
		return
	}
	http.Redirect(w, r, "/profile?notice=request_sent", http.StatusSeeOther)
}

func (h *DormitoryHandler) renderDormRequestError(w http.ResponseWriter, r *http.Request, msg string, form domain.DormitoryRequestInput) {
	base := h.renderer.Base(r, "Заявка на добавление общежития", h.unread(r))
	base.ErrorMsg = msg
	h.renderer.Page(w, r, "dorm_request", base, dormRequestView{Form: form})
}

func (h *DormitoryHandler) Options(w http.ResponseWriter, r *http.Request) {
	items, err := h.dormSvc.Search(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		http.Error(w, publicErrorMessage(err), http.StatusInternalServerError)
		return
	}
	h.renderer.Partial(w, r, "dorm_options", dormOptionsView{Items: items})
}

func feedTitle(d *domain.Dormitory) string {
	if d == nil {
		return "Все общежития"
	}
	return d.Name
}

func parseOptionalPriceQuiet(raw string) *float64 {
	v, err := parseFloatPtr(raw)
	if err != nil {
		return nil
	}
	return v
}

func (h *DormitoryHandler) unread(r *http.Request) int64 {
	n, err := h.notifSvc.UnreadCount(r.Context(), currentUser(r))
	if err != nil {
		return 0
	}
	return n
}