package handler

import(
	"fmt"
	"html/template"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"obshboxproj/internal/domain"
	"obshboxproj/internal/handler/middleware"
)

//общие данные для шапки
type BasePage struct {
	Title        string
	User         *domain.User
	CSRFToken    string
	UnreadCount  int64
	ErrorMsg     string
	SearchAction string
	SearchQuery  string
	IsFeed       bool
}

//хранит скомпилированные шаблоны страниц
type Renderer struct {
	baseDir string
	baseTmpl *template.Template
	pageTmpls map[string]*template.Template
}

func NewRenderer(dir string) (*Renderer, error) {
	r := &Renderer{
		baseDir:   dir,
		pageTmpls: make(map[string]*template.Template),
	}
	funcs := templateFuncs()

	basePath := filepath.Join(dir, "layouts", "base.gohtml")
	base, err := template.New("base").Funcs(funcs).ParseFiles(basePath)
	if err != nil {
		return nil, fmt.Errorf("парсинг базового макета: %w", err)
	}
	partials, _ := filepath.Glob(filepath.Join(dir, "partials", "*.gohtml"))
	if len(partials) > 0 {
		if _, err := base.ParseFiles(partials...); err != nil {
			return nil, fmt.Errorf("парсинг HTMX-фрагментов: %w", err)
		}
	}
	r.baseTmpl = base

	pages, err := filepath.Glob(filepath.Join(dir, "pages", "*.gohtml"))
	if err != nil || len(pages) == 0 {
		return nil, fmt.Errorf("не найдены шаблоны страниц в %s", filepath.Join(dir, "pages"))
	}
	for _, p := range pages {
		clone, err := base.Clone()
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(filepath.Base(p), ".gohtml")
		if _, err := clone.ParseFiles(p); err != nil {
			return nil, fmt.Errorf("парсинг страницы %s: %w", name, err)
		}
		r.pageTmpls[name] = clone
	}
	return r, nil
}

func (r *Renderer) Page(w http.ResponseWriter, req *http.Request, pageName string, base BasePage, data any) {
	base.User = middleware.SessionUser(req.Context())
	base.CSRFToken = middleware.CSRFToken(req.Context())
	if base.SearchAction == "" {
		base.SearchAction = "/dormitories/all"
	}
	if fv, ok := data.(feedView); ok {
		base.IsFeed = true
		base.SearchQuery = fv.Filter.Query
		if fv.CurrentDorm != nil {
			base.SearchAction = "/dormitories/" + strconv.FormatInt(fv.CurrentDorm.ID, 10)
		}
	}
	view := struct {
		BasePage
		Data any
	}{BasePage: base, Data: data}

	tmpl, ok := r.pageTmpls[pageName]
	if !ok {
		http.Error(w, "Шаблон страницы не найден: "+pageName, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "base", view); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка рендеринга страницы %s: %v\n", pageName, err)
	}
}

func (r *Renderer) Partial(w http.ResponseWriter, req *http.Request, defineName string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := r.baseTmpl.ExecuteTemplate(w, defineName, data); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка рендеринга фрагмента %s: %v\n", defineName, err)
	}
}

func (r *Renderer) Base(req *http.Request, title string, unread int64) BasePage {
	return BasePage{
		Title:        title + " — ObshBox",
		User:         middleware.SessionUser(req.Context()),
		CSRFToken:    middleware.CSRFToken(req.Context()),
		UnreadCount:  unread,
		SearchAction: "/dormitories/all",
	}
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"formatPrice": func(p *float64, deal domain.DealType) string {
			if deal == domain.DealFree {
				return "Бесплатно"
			}
			if deal == domain.DealBarter {
				return "Обмен"
			}
			if p == nil {
				return "Цена не указана"
			}
			s := strconv.FormatFloat(*p, 'f', 2, 64)
			if math.Mod(*p, 1) == 0 {
				s = strconv.FormatFloat(*p, 'f', 0, 64)
			}
			parts := strings.SplitN(s, ".", 2)
			intPart := parts[0]
			for i := len(intPart) - 3; i > 0; i -= 3 {
				intPart = intPart[:i] + " " + intPart[i:]
			}
			if len(parts) == 2 {
				return intPart + "," + parts[1] + " ₽"
			}
			return intPart + " ₽"
		},
		"formatDate": func(t time.Time) string {
			return t.Local().Format("02.01.2006")
		},
		"formatDateTime": func(t time.Time) string {
			return t.Local().Format("02.01.2006 15:04")
		},
		"relativeDay": func(t time.Time) string {
			d := time.Since(t)
			switch {
			case d < 24*time.Hour && t.Local().Day() == time.Now().Day():
				return "Сегодня"
			case d < 48*time.Hour:
				return "Вчера"
			default:
				return t.Local().Format("02.01.2006")
			}
		},
		"initials": func(name string) string {
			parts := strings.Fields(name)
			var b strings.Builder
			for i, p := range parts {
				if i >= 2 {
					break
				}
				runes := []rune(p)
				if len(runes) > 0 {
					b.WriteRune(runes[0])
				}
			}
			res := b.String()
			if res == "" {
				return "U"
			}
			return strings.ToUpper(res)
		},
		"dealBadge": func(d domain.DealType) string {
			switch d {
			case domain.DealSale:
				return "bg-blue-100 text-blue-800 border-blue-200"
			case domain.DealFree:
				return "bg-emerald-100 text-emerald-800 border-emerald-200"
			case domain.DealBarter:
				return "bg-purple-100 text-purple-800 border-purple-200"
			case domain.DealRent:
				return "bg-amber-100 text-amber-800 border-amber-200"
			default:
				return "bg-slate-100 text-slate-800"
			}
		},
		"statusBadge": func(s domain.ListingStatus) string {
			switch s {
			case domain.StatusActive:
				return "bg-emerald-100 text-emerald-800 border-emerald-200"
			case domain.StatusReserved:
				return "bg-amber-100 text-amber-800 border-amber-200"
			case domain.StatusCompleted:
				return "bg-slate-200 text-slate-700 border-slate-300"
			case domain.StatusRemoved:
				return "bg-red-100 text-red-800 border-red-200"
			default:
				return "bg-slate-100 text-slate-800"
			}
		},
		"priceVal": func(p *float64) string {
			if p == nil {
				return ""
			}
			return strconv.FormatFloat(*p, 'f', -1, 64)
		},
		"ptrEq": func(a, b *int64) bool {
			if a == nil || b == nil {
				return false
			}
			return *a == *b
		},
		"seq": func(n int) []int {
			out := make([]int, n)
			for i := range out {
				out[i] = i + 1
			}
			return out
		},
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
		"ptr": func(v int64) *int64 { return &v },
		"dict": func(pairs ...any) map[string]any {
			m := make(map[string]any, len(pairs)/2)
			for i := 0; i+1 < len(pairs); i += 2 {
				if k, ok := pairs[i].(string); ok {
					m[k] = pairs[i+1]
				}
			}
			return m
		},
	}
}