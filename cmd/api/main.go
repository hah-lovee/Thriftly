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
	cfg, err := Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Контекст отменится при Ctrl+C или SIGTERM.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// Создаём пул подключений к PostgreSQL.
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}
	defer pool.Close()

	// Создаём клиент к MinIO
	client, err := minio.New(cfg.MinioURL, &minio.Options{
		Creds: credentials.NewStaticV4(
			cfg.MinioUser,
			cfg.MinioPassword,
			""),
		Secure: false,
	})
	if err != nil {
		return fmt.Errorf("create minio client: %w", err)
	}

	// Проверяем, что база данных доступна.
	pingCtx, cancel := context.WithTimeout(ctx, cfg.ShutdownTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	// Выбираем способ авторизации.
	var authenticator httpapi.Authenticator

	switch cfg.AuthMode {
	case AuthModeDev:
		authenticator = httpapi.DevAuthenticator{}
	case AuthModeTelegram:
		const defaultMaxAuthAge = 24 * time.Hour
		authenticator = httpapi.NewTelegramAuthenticator(cfg.BotToken, time.Now, defaultMaxAuthAge)
	default:
		return fmt.Errorf("invalid auth mode: %s", cfg.AuthMode)
	}

	// 0. хранилище картинок
	imageStorage, err := storage.NewImageStorage(ctx, client, cfg.BucketName)
	if err != nil {
		return fmt.Errorf("Image Storage: %w", err)
	}

	// 1. репозиторий для бизнес-логики магазина.
	// реализует интерфейс shop.Repository.
	shopRepo := postgres.NewShop(pool)

	// 2. сервис, передаём ему репозиторий.
	shopService := shop.NewService(shopRepo, imageStorage, cfg.BookingTTL)

	// 3. HTTP-хендлер и передаём ему сервис.
	handler := httpapi.NewHandler(shopService, cfg.MediaBaseURL)

	// 4. Создаём HTTP-сервер.
	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewRouter(
			authenticator,
			postgres.NewUsers(pool),
			user.GenUUID,
			handler,
			cfg.CORSOrigin, // origin фронта для CORS; пусто — CORS выключен
		),
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	// Канал для получения ошибки запуска сервера.
	errCh := make(chan error, 1)

	go func() {
		logger.Info("starting server", "addr", cfg.HTTPAddr)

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
