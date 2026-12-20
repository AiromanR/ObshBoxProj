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
	renderer, err := handler.NewRenderer(cfg.TemplatesDir)
	if err != nil {
		return nil, err
	}

	userRepo := repository.NewUserRepository(db)
	//dormRepo := repository.NewDormitoryRepository(db)
	listRepo := repository.NewListingRepository(db)
	notifRepo := repository.NewNotificationRepository(db)

	var vkClient service.VKProvider
	if cfg.VKClientID != "" {
		vkClient = vkid.New(cfg.VKClientID, cfg.VKClientSecret, cfg.VKRedirectURI)
	} else if !cfg.DevAuthEnabled {
		log.Println("ВНИМАНИЕ: VK_CLIENT_ID не задан и DEV_AUTH_ENABLED=false — вход пользователей недоступен")
	}
	authSvc := service.NewAuthService(userRepo, vkClient, cfg.JWTSecret, cfg.SessionTTL, cfg.DevAuthEnabled)
	notifSvc := service.NewNotificationService(notifRepo)
	profileSvc := service.NewProfileService(userRepo, listRepo)

	authH := handler.NewAuthHandler(cfg, authSvc, notifSvc, profileSvc, renderer)

	r := chi.NewRouter()
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)
	r.Use(middleware.Auth(authSvc))
	r.Use(middleware.CSRF)

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir(cfg.StaticDir))))
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ObshBox работает"))
	})

	r.Get("/login", authH.ShowLogin)
	r.Get("/auth/vk", authH.StartVK)
	r.Get("/auth/vk/callback", authH.Callback)
	r.Post("/auth/dev", authH.DevLogin)
	r.Post("/logout", authH.Logout)

	r.Get("/private-check", requireAuth(func(w http.ResponseWriter, r *http.Request) {
		u := middleware.SessionUser(r.Context())
		w.Write([]byte("Вы вошли как " + u.FullName + " (" + string(u.Role) + ")"))
	}))

	return r, nil
}

func requireAuth(h http.HandlerFunc) http.HandlerFunc {
	next := middleware.RequireAuth(h)
	return func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	}
}
