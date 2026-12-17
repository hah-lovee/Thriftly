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
	"github.com/hah-lovee/Thriftly/internal/shop"
	"github.com/hah-lovee/Thriftly/internal/storage"
	"github.com/hah-lovee/Thriftly/internal/transport/httpapi"
	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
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

	// Контекст отменится при Ctrl+C или SIGTERM.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// Создаём пул подключений к PostgreSQL.
	pool, err := pgxpool.New(ctx, getenv("DATABASE_URL", ""))
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}
	defer pool.Close()

	// Создаём клиент к MinIO
	client, err := minio.New(getenv("MINIO_URL", "minioURLmissing"), &minio.Options{
		Creds: credentials.NewStaticV4(
			getenv("MINIO_USER", ""),
			getenv("MINIO_PASSWORD", ""),
			""),
		Secure: false,
	})
	if err != nil {
		return fmt.Errorf("create minio client: %w", err)
	}

	// Проверяем, что база данных доступна.
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	// Выбираем способ авторизации.
	authMode := getenv("AUTH_MODE", "dev")
	var authenticator httpapi.Authenticator

	if authMode == "dev" {
		authenticator = httpapi.DevAuthenticator{}
	} else {
		// Продакшен-авторизация будет добавлена позже.
		return fmt.Errorf("authenticator does not exist")
	}

	// 0. хранилище картинок
	imageStorage, err := storage.NewImageStorage(ctx, client, getenv("BUCKET_NAME", "bucketNameMissing"))
	if err != nil {
		return fmt.Errorf("Image Storage: %w", err)
	}

	// 1. репозиторий для бизнес-логики магазина.
	// реализует интерфейс shop.Repository.
	shopRepo := postgres.NewShop(pool)

	// 2. сервис, передаём ему репозиторий.
	shopService := shop.NewService(shopRepo, imageStorage)

	// 3. HTTP-хендлер и передаём ему сервис.
	handler := httpapi.NewHandler(shopService, getenv("MEDIA_BASE_URL", ""))

	// 4. Создаём HTTP-сервер.
	srv := &http.Server{
		Addr: addr,
		Handler: httpapi.NewRouter(
			authenticator,
			postgres.NewUsers(pool),
			user.GenUUID,
			handler, // добавим этот аргумент в NewRouter
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Канал для получения ошибки запуска сервера.
	errCh := make(chan error, 1)

	go func() {
		logger.Info("starting server", "addr", addr)

		if err := srv.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err

	case <-ctx.Done():
		logger.Info("shutting down server")
	}

	// Даём активным запросам до 10 секунд на завершение.
	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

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
