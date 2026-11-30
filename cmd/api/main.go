package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hah-lovee/Thriftly/internal/postgres"
	"github.com/hah-lovee/Thriftly/internal/transport/httpapi"
	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {

	_ = godotenv.Load()
	addr := getenv("HTTP_ADDR", ":9091")

	// ctx отменится при ctrl+c или SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, getenv("DATABASE_URL", ""))
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("Ping database: %w", err)
	}

	auth_mode := getenv("AUTH_MODE", "dev")
	var authenticator httpapi.Authenticator
	if auth_mode == "dev" {
		authenticator = httpapi.DevAuthenticator{}
	} else {
		// прод будет позже
		return fmt.Errorf("authenticator not exist")
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewRouter(authenticator, postgres.NewUsersPool(pool), user.GenUUID),
		ReadHeaderTimeout: 5 * time.Second,  // время на получение заголовков
		ReadTimeout:       10 * time.Second, // время на чтение всего запроса
		WriteTimeout:      10 * time.Second, // время на запись ответа
		IdleTimeout:       60 * time.Second, // время на поддержание соединения
	}

	// чтобы не было утечки горутины
	errCh := make(chan error, 1)
	// starting server
	go func() {
		logger.Info("starting server", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	// сервер не смог стартовать
	case err := <-errCh:
		return err
	// прилетел сигнал на остановку
	case <-ctx.Done():
		logger.Info("shutting down server")
	}

	// создание контекста с таймаутом, чтобы завершить все активные соединения
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// пробуем выключиить сервер, если не получилось - возвращаем ошибку
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server stopped gracefully")
	return nil
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
