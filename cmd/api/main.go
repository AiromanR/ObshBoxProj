package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"obshboxproj/internal/config"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("Завершение работы: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	router := newRouter(cfg)
	
	srv := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second,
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

func newRouter(cfg *config.Config) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ObshBox работает"))
	})

	return r
}