package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"path"
	"path/filepath"
	"strings"

	"obshboxproj/internal/config"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"obshboxproj/internal/repository"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"obshboxproj/internal/handler"
	"obshboxproj/internal/handler/middleware"
	"obshboxproj/internal/service"
	"obshboxproj/pkg/vkid"

	"obshboxproj/internal/storage"

)

func main() {
	migrateOnly := flag.Bool("migrate", false, "Выполнить только миграции и завершить работу")
	flag.Parse()

	if err := run(*migrateOnly); err != nil {
		log.Fatalf("Завершение работы: %v", err)
	}
}

func run(migrateOnly bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := repository.NewDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := applyMigrations(ctx, db, cfg.MigrationsDir); err != nil {
		return err
	}
	if migrateOnly {
		log.Println("Миграции успешно применены. Завершение работы.")
		return nil
	}

	router, err := newRouter(db, cfg)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("ObshBox запущен на http://localhost%s (DEV_AUTH_ENABLED=%v)", cfg.HTTPAddr, cfg.DevAuthEnabled)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("ошибка HTTP-сервера: %v", err)
		}
	}()

	<-shutdownCtx.Done()
	log.Println("Завершение работы сервера...")
	graceCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(graceCtx)
}

func applyMigrations(ctx context.Context, db *repository.DB, dir string) error {
	sqlDB := stdlib.OpenDBFromPool(db.Pool())
	defer sqlDB.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		return nil
	}
	return goose.UpContext(ctx, sqlDB, dir)
}

func newRouter(db *repository.DB, cfg *config.Config) (http.Handler, error) {
	files, err := storage.NewLocalStorage(cfg.UploadDir, cfg.MaxUploadBytes)
	if err != nil {
		return nil, err
	}
	renderer, err := handler.NewRenderer(cfg.TemplatesDir)
	if err != nil {
		return nil, err
	}

	userRepo := repository.NewUserRepository(db)
	dormRepo := repository.NewDormitoryRepository(db)
	listRepo := repository.NewListingRepository(db)
	notifRepo := repository.NewNotificationRepository(db)

	var vkClient service.VKProvider
	if cfg.VKClientID != "" {
		vkClient = vkid.New(cfg.VKClientID, cfg.VKClientSecret, cfg.VKRedirectURI)
	} else if !cfg.DevAuthEnabled {
		log.Println("ВНИМАНИЕ: VK_CLIENT_ID не задан и DEV_AUTH_ENABLED=false — вход пользователей недоступен")
	}
		authSvc := service.NewAuthService(userRepo, vkClient, cfg.JWTSecret, cfg.SessionTTL, cfg.DevAuthEnabled)
	dormSvc := service.NewDormitoryService(db, dormRepo, userRepo, notifRepo, files)
	listingSvc := service.NewListingService(db, listRepo, dormRepo, notifRepo, files, cfg.MaxPhotos)
	profileSvc := service.NewProfileService(userRepo, listRepo)
	notifSvc := service.NewNotificationService(notifRepo)

	authH := handler.NewAuthHandler(cfg, authSvc, notifSvc, profileSvc, renderer)
	dormH := handler.NewDormitoryHandler(cfg, dormSvc, listingSvc, notifSvc, renderer, cfg.MaxUploadBytes)
	listingH := handler.NewListingHandler(cfg, listingSvc, dormSvc, notifSvc, renderer)
	profileH := handler.NewProfileHandler(profileSvc, dormSvc, notifSvc, renderer)
	notifH := handler.NewNotificationHandler(notifSvc, renderer)
	adminH := handler.NewAdminHandler(dormSvc, profileSvc, notifSvc, renderer)

	r := chi.NewRouter()
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(middleware.Auth(authSvc))
	r.Use(middleware.CSRF)

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir(cfg.StaticDir))))
	r.Get("/uploads/*", serveUpload(cfg.UploadDir))

	r.Get("/login", authH.ShowLogin)
	r.Get("/auth/vk", authH.StartVK)
	r.Get("/auth/vk/callback", authH.Callback)
	r.Post("/auth/dev", authH.DevLogin)
	r.Post("/logout", authH.Logout)

	r.Get("/", dormH.Home)
	r.Get("/dormitories", dormH.List)
	r.Get("/dormitories/request", requireAuth(dormH.ShowRequestForm))
	r.Post("/dormitories/request", requireAuth(dormH.SubmitRequest))
	r.Post("/dormitories/popup", requireAuth(dormH.AckPopup))
	r.Get("/dormitories/options", requireAuth(dormH.Options))
	r.Get("/dormitories/{id}", dormH.Feed)

	r.Get("/listings/new", requireAuth(listingH.NewForm))
	r.Post("/listings", requireAuth(listingH.Create))
	r.Get("/listings/{id}", listingH.Show)
	r.Get("/listings/{id}/edit", requireAuth(listingH.EditForm))
	r.Post("/listings/{id}/update", requireAuth(listingH.Update))
	r.Post("/listings/{id}/status", requireAuth(listingH.ChangeStatus))
	r.Post("/listings/{id}/delete", requireAuth(listingH.Delete))
	r.Post("/listings/{id}/photos/{photoID}/delete", requireAuth(listingH.DeletePhoto))

	r.Get("/profile", requireAuth(profileH.Show))
	r.Post("/profile/name", requireAuth(profileH.UpdateName))
	r.Post("/profile/dormitory", requireAuth(profileH.SetDormitory))

	r.Get("/notifications", requireAuth(notifH.Page))
	r.Get("/notifications/dropdown", requireAuth(notifH.Dropdown))
	r.Post("/notifications/read", requireAuth(notifH.MarkAllRead))

	r.Route("/admin", func(admin chi.Router) {
		admin.Use(middleware.RequireAdmin)
		admin.Get("/", adminH.Panel)
		admin.Post("/requests/{id}/approve", adminH.ApproveRequest)
		admin.Post("/requests/{id}/reject", adminH.RejectRequest)
		admin.Post("/dormitories", adminH.CreateDormitory)
		admin.Post("/dormitories/{id}/update", adminH.UpdateDormitory)
		admin.Post("/dormitories/{id}/delete", adminH.DeleteDormitory)
		admin.Post("/moderators/{id}", adminH.SetModerator)
	})

	return r, nil
}

func requireAuth(h http.HandlerFunc) http.HandlerFunc {
	next := middleware.RequireAuth(h)
	return func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	}
}

func serveUpload(uploadDir string) http.HandlerFunc {
	root, err := filepath.Abs(uploadDir)
	if err != nil {
		root = uploadDir
	}
	return func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/uploads/")
		cleaned := path.Clean("/" + rel)
		if cleaned == "/" || strings.Contains(cleaned, "..") {
			http.NotFound(w, r)
			return
		}
		full := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(cleaned, "/")))
		if !strings.HasPrefix(full, root+string(filepath.Separator)) {
			http.NotFound(w, r)
			return
		}
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, full)
	}
}