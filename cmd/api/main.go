package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {

	addr := getenv("HTTP_ADDR", ":9091")

	router := gin.Default()
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status": "ok",
		})
	})

	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,  // время на получение заголовков
		ReadTimeout:       10 * time.Second, // время на чтение всего запроса
		WriteTimeout:      10 * time.Second, // время на запись ответа
		IdleTimeout:       60 * time.Second, // время на поддержание соединения
	}

	// ctx отменится при ctrl+c или SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// чтобы не было утечки горутины
	errCh := make(chan error, 1)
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
