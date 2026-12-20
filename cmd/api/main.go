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

	router := newRouter(cfg)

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

func newRouter(cfg *config.Config) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ObshBox работает"))
	})

	return r
}
