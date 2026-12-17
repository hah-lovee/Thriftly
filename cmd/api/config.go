package main

import (
	"fmt"
	"os"
	"time"

	"github.com/joho/godotenv"
)

type AuthMode string

const (
	AuthModeDev      AuthMode = "dev"
	AuthModeTelegram AuthMode = "telegram"
)

const (
	defaultHTTPAddr          = ":8080"
	defaultPingTimeout       = 5 * time.Second
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 10 * time.Second
	defaultWriteTimeout      = 10 * time.Second
	defaultIdleTimeout       = 60 * time.Second
	defaultShutdownTimeout   = 10 * time.Second
	defaultBookingTTL        = 24 * time.Hour
)

type Config struct {
	HTTPAddr          string        `yaml:"http_addr"`
	DatabaseURL       string        `yaml:"database_url"`
	AuthMode          AuthMode      `yaml:"auth_mode"`
	BotToken          string        `yaml:"bot_token"`
	PingTimeout       time.Duration `yaml:"ping_timeout"`
	ReadHeaderTimeout time.Duration `yaml:"read_header_timeout"`
	ReadTimeout       time.Duration `yaml:"read_timeout"`
	IdleTimeout       time.Duration `yaml:"idle_timeout"`
	WriteTimeout      time.Duration `yaml:"write_timeout"`
	ShutdownTimeout   time.Duration `yaml:"shutdown_timeout"`
	BookingTTL        time.Duration `yaml:"booking_ttl"`
	CORSOrigin        string        `yaml:"cors_origin"`
	MinioURL          string        `yaml:"minio_url"`
	MinioUser         string        `yaml:"minio_user"`
	MinioPassword     string        `yaml:"minio_password"`
	BucketName        string        `yaml:"bucket_name"`
	MediaBaseURL      string        `yaml:"media_base_url"`
}

func Load() (Config, error) {
	_ = godotenv.Load()

	return load(os.Getenv)
}

func load(getenv func(string) string) (Config, error) {
	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is not set")
	}
	authmode := getenv("AUTH_MODE")
	if authmode != string(AuthModeDev) && authmode != string(AuthModeTelegram) {
		return Config{}, fmt.Errorf("invalid AUTH_MODE: %s (allowed: dev, telegram)", authmode)
	}
	botToken := getenv("BOT_TOKEN")
	if authmode == string(AuthModeTelegram) && botToken == "" {
		return Config{}, fmt.Errorf("BOT_TOKEN is required when AUTH_MODE=telegram")
	}
	bookingTTLStr := getenv("BOOKING_TTL")
	var bookingTTL time.Duration
	if bookingTTLStr == "" {
		bookingTTL = defaultBookingTTL
	} else {
		var err error
		bookingTTL, err = time.ParseDuration(bookingTTLStr)
		if err != nil {
			return Config{}, fmt.Errorf("invalid BOOKING_TTL: %w", err)
		}
	}

	if bookingTTL <= 0 {
		return Config{}, fmt.Errorf("BOOKING_TTL must be positive")
	}

	minioURL := getenv("MINIO_URL")
	if minioURL == "" {
		return Config{}, fmt.Errorf("MINIO_URL is not set")
	}
	minioUser := getenv("MINIO_USER")
	if minioUser == "" {
		return Config{}, fmt.Errorf("MINIO_USER is not set")
	}
	minioPassword := getenv("MINIO_PASSWORD")
	if minioPassword == "" {
		return Config{}, fmt.Errorf("MINIO_PASSWORD is not set")
	}
	bucketName := getenv("BUCKET_NAME")
	if bucketName == "" {
		return Config{}, fmt.Errorf("BUCKET_NAME is not set")
	}

	return Config{
		HTTPAddr:          getEnvOrDefault(getenv, "HTTP_ADDR", defaultHTTPAddr),
		DatabaseURL:       databaseURL,
		AuthMode:          AuthMode(authmode),
		BotToken:          botToken,
		PingTimeout:       defaultPingTimeout,
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		IdleTimeout:       defaultIdleTimeout,
		WriteTimeout:      defaultWriteTimeout,
		ShutdownTimeout:   defaultShutdownTimeout,
		BookingTTL:        bookingTTL,
		CORSOrigin:        getenv("CORS_ORIGIN"), // пусто — CORS выключен (контракт, раздел 7)
		MinioURL:          minioURL,
		MinioUser:         minioUser,
		MinioPassword:     minioPassword,
		BucketName:        bucketName,
		MediaBaseURL:      getenv("MEDIA_BASE_URL"), // может быть пустым
	}, nil
}

func getEnvOrDefault(getenv func(string) string, key, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}
	return fallback
}
