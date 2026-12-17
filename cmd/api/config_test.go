package main

import (
	"strings"
	"testing"
	"time"
)

const testDatabaseURL = "postgres://hahlovee:1234@localhost:5432/thriftly?sslmode=disable"

// stubGetenv возвращает getenv-функцию, читающую переданную карту.
// Отсутствующий ключ даёт пустую строку — как os.Getenv.
func stubGetenv(env map[string]string) func(string) string {
	return func(key string) string {
		return env[key]
	}
}

// baseEnv — минимально валидное окружение; overrides перекрывает ключи.
// Пустое значение в overrides равносильно незаданной переменной.
func baseEnv(overrides map[string]string) map[string]string {
	env := map[string]string{
		"DATABASE_URL":   testDatabaseURL,
		"AUTH_MODE":      "dev",
		"MINIO_URL":      "localhost:9000",
		"MINIO_USER":     "minio",
		"MINIO_PASSWORD": "secret",
		"BUCKET_NAME":    "images",
	}
	for k, v := range overrides {
		env[k] = v
	}
	return env
}

// baseWant — ожидаемый Config для baseEnv; mutate правит отличающиеся поля.
func baseWant(mutate func(*Config)) Config {
	c := Config{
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
		MinioURL:          "localhost:9000",
		MinioUser:         "minio",
		MinioPassword:     "secret",
		BucketName:        "images",
	}
	if mutate != nil {
		mutate(&c)
	}
	return c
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
			env:  baseEnv(nil),
			want: baseWant(nil),
		},
		{
			name: "HTTP_ADDR overrides default",
			env:  baseEnv(map[string]string{"HTTP_ADDR": ":9999"}),
			want: baseWant(func(c *Config) { c.HTTPAddr = ":9999" }),
		},
		{
			// Пустая строка означает «переменная не задана»:
			// срабатывает fallback на дефолт, а не пустой адрес.
			name: "empty HTTP_ADDR falls back to default",
			env:  baseEnv(map[string]string{"HTTP_ADDR": ""}),
			want: baseWant(nil),
		},
		{
			// telegram требует BOT_TOKEN; load() его пропускает,
			// отказ для неизвестных режимов живёт в run().
			name: "telegram mode with bot token",
			env: baseEnv(map[string]string{
				"AUTH_MODE": "telegram",
				"BOT_TOKEN": "123:abc",
			}),
			want: baseWant(func(c *Config) {
				c.AuthMode = AuthModeTelegram
				c.BotToken = "123:abc"
			}),
		},
		{
			// Явный BOOKING_TTL переопределяет дефолт.
			name: "BOOKING_TTL=2h overrides default",
			env:  baseEnv(map[string]string{"BOOKING_TTL": "2h"}),
			want: baseWant(func(c *Config) { c.BookingTTL = 2 * time.Hour }),
		},
		{
			// MEDIA_BASE_URL необязателен и попадает в конфиг как есть.
			name: "MEDIA_BASE_URL is optional and passed through",
			env:  baseEnv(map[string]string{"MEDIA_BASE_URL": "https://cdn.example.com"}),
			want: baseWant(func(c *Config) { c.MediaBaseURL = "https://cdn.example.com" }),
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
			name:      "unknown auth mode",
			env:       baseEnv(map[string]string{"AUTH_MODE": "staging"}),
			wantInErr: "AUTH_MODE",
		},
		{
			name:      "empty auth mode",
			env:       baseEnv(map[string]string{"AUTH_MODE": ""}),
			wantInErr: "AUTH_MODE",
		},
		{
			// Проверка чувствительна к регистру: "DEV" — неизвестный режим.
			name:      "auth mode is case sensitive",
			env:       baseEnv(map[string]string{"AUTH_MODE": "DEV"}),
			wantInErr: "AUTH_MODE",
		},
		{
			name:      "telegram mode without bot token",
			env:       baseEnv(map[string]string{"AUTH_MODE": "telegram"}),
			wantInErr: "BOT_TOKEN",
		},
		{
			name:      "invalid BOOKING_TTL",
			env:       baseEnv(map[string]string{"BOOKING_TTL": "soon"}),
			wantInErr: "BOOKING_TTL",
		},
		{
			// Ноль проходит ParseDuration, но отвергается проверкой позитивности.
			name:      "zero BOOKING_TTL",
			env:       baseEnv(map[string]string{"BOOKING_TTL": "0"}),
			wantInErr: "BOOKING_TTL must be positive",
		},
		{
			name:      "negative BOOKING_TTL",
			env:       baseEnv(map[string]string{"BOOKING_TTL": "-1h"}),
			wantInErr: "BOOKING_TTL must be positive",
		},
		{
			name:      "missing MINIO_URL",
			env:       baseEnv(map[string]string{"MINIO_URL": ""}),
			wantInErr: "MINIO_URL",
		},
		{
			name:      "missing MINIO_USER",
			env:       baseEnv(map[string]string{"MINIO_USER": ""}),
			wantInErr: "MINIO_USER",
		},
		{
			name:      "missing MINIO_PASSWORD",
			env:       baseEnv(map[string]string{"MINIO_PASSWORD": ""}),
			wantInErr: "MINIO_PASSWORD",
		},
		{
			name:      "missing BUCKET_NAME",
			env:       baseEnv(map[string]string{"BUCKET_NAME": ""}),
			wantInErr: "BUCKET_NAME",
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
