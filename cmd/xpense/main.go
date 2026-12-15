package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"xpense/internal/db"
	"xpense/internal/handlers"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := env("XPENSE_ADDR", ":8080")
	dbPath := env("XPENSE_DB", "data/xpense.db")
	staticDir := env("XPENSE_STATIC", "web/dist")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := db.Open(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer store.Close()
	budgets := db.NewBudgets(store, filepath.Join(filepath.Dir(dbPath), "budgets"))
	defer budgets.Close()

	if len(os.Args) > 1 && os.Args[1] == "reset-auth" {
		if err := store.ResetAuth(ctx); err != nil {
			return fmt.Errorf("reset auth: %w", err)
		}
		log.Println("Вход администратора сброшен. При следующем открытии приложение предложит заново задать пароль или привязать аутентификатор; данные сохранены.")
		return nil
	}

	setupToken := os.Getenv("XPENSE_SETUP_TOKEN")
	if ready, err := store.AdminReady(ctx); err == nil && !ready {
		if setupToken == "" {
			log.Println("Аккаунта ещё нет: первый, кто откроет приложение, создаст его. На публичном сервере задайте XPENSE_SETUP_TOKEN.")
		} else {
			log.Println("Аккаунта ещё нет: для создания понадобится XPENSE_SETUP_TOKEN.")
		}
	}

	if _, err := os.Stat(staticDir); err != nil {
		log.Printf("static dir %q not found; serving API only", staticDir)
		staticDir = ""
	}

	srv := &http.Server{
		Addr: addr,
		Handler: handlers.NewRouter(budgets, handlers.Options{
			StaticDir:  staticDir,
			SetupToken: setupToken,
			TrustProxy: os.Getenv("XPENSE_TRUST_PROXY") == "1",
			UpdateDir:  os.Getenv("XPENSE_UPDATE_DIR"),
			BackupDir:  filepath.Join(filepath.Dir(dbPath), "backups"),
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      6 * time.Minute,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("XPense listening on %s (db: %s)", addr, dbPath)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("server: %w", err)
		}
		return nil
	case <-ctx.Done():
	}
	log.Println("shutting down…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
