package main

import (
	"strings"
	"testing"
	"time"
)

const testDatabaseURL = "postgres://hahlovee:1234@localhost:5432/thriftly?sslmode=disable"

// stubGetenv возвращает getenv-функцию, читающую переданную карту.
// Отсутствующий ключ даёт пустую строку — как os.Getenv.
// Реальное окружение и .env-файл не затрагиваются.
func stubGetenv(env map[string]string) func(string) string {
	return func(key string) string {
		return env[key]
	}
}

// Валидные конфигурации: каждый сценарий проверяет весь Config,
// чтобы изменение дефолта не прошло незамеченным.
func TestLoad_Valid(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want Config
	}{
		{
			name: "defaults for optional variables",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "dev",
			},
			want: Config{
				HTTPAddr:          ":8080",
				DatabaseURL:       testDatabaseURL,
				AuthMode:          AuthModeDev,
				PingTimeout:       5 * time.Second,
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				IdleTimeout:       60 * time.Second,
				WriteTimeout:      10 * time.Second,
				ShutdownTimeout:   10 * time.Second,
				BookingTTL:        24 * time.Hour,
			},
		},
		{
			name: "HTTP_ADDR overrides default",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "dev",
				"HTTP_ADDR":    ":9999",
			},
			want: Config{
				HTTPAddr:          ":9999",
				DatabaseURL:       testDatabaseURL,
				AuthMode:          AuthModeDev,
				PingTimeout:       5 * time.Second,
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				IdleTimeout:       60 * time.Second,
				WriteTimeout:      10 * time.Second,
				ShutdownTimeout:   10 * time.Second,
				BookingTTL:        24 * time.Hour,
			},
		},
		{
			// Пустая строка означает «переменная не задана»:
			// срабатывает fallback на дефолт, а не пустой адрес.
			name: "empty HTTP_ADDR falls back to default",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "dev",
				"HTTP_ADDR":    "",
			},
			want: Config{
				HTTPAddr:          ":8080",
				DatabaseURL:       testDatabaseURL,
				AuthMode:          AuthModeDev,
				PingTimeout:       5 * time.Second,
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				IdleTimeout:       60 * time.Second,
				WriteTimeout:      10 * time.Second,
				ShutdownTimeout:   10 * time.Second,
				BookingTTL:        24 * time.Hour,
			},
		},
		{
			// telegram — валидное значение константы AuthModeTelegram:
			// load() его пропускает, отказ живёт в run() (switch по AuthMode).
			name: "prod mode passes config validation",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "prod",
			},
			want: Config{
				HTTPAddr:          ":8080",
				DatabaseURL:       testDatabaseURL,
				AuthMode:          AuthModeTelegram,
				PingTimeout:       5 * time.Second,
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				IdleTimeout:       60 * time.Second,
				WriteTimeout:      10 * time.Second,
				ShutdownTimeout:   10 * time.Second,
				BookingTTL:        24 * time.Hour,
			},
		},
		{
			// Явный BOOKING_TTL переопределяет дефолт: сервис получит
			// именно его — deadline брони = now + BookingTTL.
			name: "BOOKING_TTL=2h overrides default",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "dev",
				"BOOKING_TTL":  "2h",
			},
			want: Config{
				HTTPAddr:          ":8080",
				DatabaseURL:       testDatabaseURL,
				AuthMode:          AuthModeDev,
				PingTimeout:       5 * time.Second,
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       10 * time.Second,
				IdleTimeout:       60 * time.Second,
				WriteTimeout:      10 * time.Second,
				ShutdownTimeout:   10 * time.Second,
				BookingTTL:        2 * time.Hour,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := load(stubGetenv(tt.env))

			if err != nil {
				t.Fatalf("load(): err = %v, want nil", err)
			}
			// Config состоит из скалярных полей, сравнение по == корректно.
			if got != tt.want {
				t.Errorf("load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Ошибки конфигурации: в сообщении должно быть понятно, какая проверка
// сработала; Config при ошибке — нулевой, без частично заполненных полей.
func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name      string
		env       map[string]string
		wantInErr string
	}{
		{
			name:      "empty environment",
			env:       map[string]string{},
			wantInErr: "DATABASE_URL",
		},
		{
			name:      "auth mode without database url",
			env:       map[string]string{"AUTH_MODE": "dev"},
			wantInErr: "DATABASE_URL",
		},
		{
			name: "unknown auth mode",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "staging",
			},
			wantInErr: "AUTH_MODE",
		},
		{
			name: "empty auth mode",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
			},
			wantInErr: "AUTH_MODE",
		},
		{
			// Проверка чувствительна к регистру: "DEV" — неизвестный режим.
			name: "auth mode is case sensitive",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "DEV",
			},
			wantInErr: "AUTH_MODE",
		},
		{
			// BOOKING_TTL, который не парсится как duration,
			// должен называть переменную в тексте ошибки.
			name: "invalid BOOKING_TTL",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "dev",
				"BOOKING_TTL":  "soon",
			},
			wantInErr: "BOOKING_TTL",
		},
		{
			// Ноль проходит ParseDuration, но отвергается проверкой
			// позитивности: бронь с нулевым TTL истекла бы мгновенно.
			name: "zero BOOKING_TTL",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "dev",
				"BOOKING_TTL":  "0",
			},
			wantInErr: "BOOKING_TTL must be positive",
		},
		{
			name: "negative BOOKING_TTL",
			env: map[string]string{
				"DATABASE_URL": testDatabaseURL,
				"AUTH_MODE":    "dev",
				"BOOKING_TTL":  "-1h",
			},
			wantInErr: "BOOKING_TTL must be positive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := load(stubGetenv(tt.env))

			if err == nil {
				t.Fatalf("load() = %+v, want error", got)
			}
			if !strings.Contains(err.Error(), tt.wantInErr) {
				t.Errorf("load() error = %q, want containing %q", err, tt.wantInErr)
			}
			if got != (Config{}) {
				t.Errorf("load() = %+v together with an error, want zero Config", got)
			}
		})
	}
}
