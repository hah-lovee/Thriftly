package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// TelegramAuthenticator implements Authenticator using Telegram Mini Apps initData.
// See: https://core.telegram.org/bots/webapps#validating-data-received-from-the-mini-app
type TelegramAuthenticator struct {
	botToken   string
	now        func() time.Time
	maxAuthAge time.Duration
}

var _ Authenticator = TelegramAuthenticator{}

// TelegramUser represents the user field in initData.
type TelegramUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// NewTelegramAuthenticator creates a new TelegramAuthenticator.
// maxAuthAge is the maximum allowed age of the auth data (e.g., 24 * time.Hour).
func NewTelegramAuthenticator(botToken string, now func() time.Time, maxAuthAge time.Duration) TelegramAuthenticator {
	return TelegramAuthenticator{
		botToken:   botToken,
		now:        now,
		maxAuthAge: maxAuthAge,
	}
}

// RecognizeUser parses the Authorization header with "tma" prefix and validates initData.
func (a TelegramAuthenticator) RecognizeUser(req *http.Request) (*Identity, error) {
	authHeader := req.Header.Get("Authorization")
	if authHeader == "" {
		return nil, fmt.Errorf("%w: missing Authorization header", ErrUnauthorized)
	}

	// Strict prefix check: must be exactly "tma "
	const prefix = "tma "
	if !strings.HasPrefix(authHeader, prefix) {
		return nil, fmt.Errorf("%w: invalid prefix (expected 'tma ')", ErrUnauthorized)
	}

	initData := strings.TrimPrefix(authHeader, prefix)
	if initData == "" {
		return nil, fmt.Errorf("%w: empty initData", ErrUnauthorized)
	}

	// Parse query string
	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid initData format", ErrUnauthorized)
	}

	// Get hash from initData
	hash := values.Get("hash")
	if hash == "" {
		return nil, fmt.Errorf("%w: missing hash field", ErrUnauthorized)
	}

	// Build data_check_string: all fields except hash, sorted by key, key=value\n format
	dataCheckString := buildDataCheckString(values)

	// Compute expected hash
	secretKey := hmacSHA256([]byte("WebAppData"), []byte(a.botToken))
	expectedHash := hmacSHA256(secretKey, []byte(dataCheckString))

	// Compare using constant-time comparison
	got, err := hex.DecodeString(hash)
	if err != nil || !hmac.Equal(got, expectedHash) {
		return nil, fmt.Errorf("%w: invalid hash", ErrUnauthorized)
	}

	// Parse and validate auth_date
	authDateStr := values.Get("auth_date")
	if authDateStr == "" {
		return nil, fmt.Errorf("%w: missing auth_date", ErrUnauthorized)
	}

	var authDateUnix int64
	if _, err := fmt.Sscanf(authDateStr, "%d", &authDateUnix); err != nil {
		return nil, fmt.Errorf("%w: invalid auth_date format", ErrUnauthorized)
	}

	authDate := time.Unix(authDateUnix, 0)
	now := a.now()

	// Check if auth_date is in the future
	if authDate.After(now) {
		return nil, fmt.Errorf("%w: auth_date is in the future", ErrUnauthorized)
	}

	// Check if auth data is too old
	if now.Sub(authDate) > a.maxAuthAge {
		return nil, fmt.Errorf("%w: auth_data expired", ErrUnauthorized)
	}

	// Parse user field
	userJSON := values.Get("user")
	if userJSON == "" {
		return nil, fmt.Errorf("%w: missing user field", ErrUnauthorized)
	}

	var tgUser TelegramUser
	if err := json.Unmarshal([]byte(userJSON), &tgUser); err != nil {
		return nil, fmt.Errorf("%w: invalid user field JSON", ErrUnauthorized)
	}

	if tgUser.ID <= 0 {
		return nil, fmt.Errorf("%w: invalid user id", ErrUnauthorized)
	}

	return &Identity{
		TelegramID: tgUser.ID,
		Username:   tgUser.Username,
	}, nil
}

// buildDataCheckString creates the data_check_string for HMAC validation.
// All fields except 'hash' are included, sorted by key, format: key=value\n
func buildDataCheckString(values url.Values) string {
	// Get all keys except 'hash'
	var keys []string
	for key := range values {
		if key != "hash" {
			keys = append(keys, key)
		}
	}

	// Sort keys alphabetically
	sort.Strings(keys)

	// Build the string: key=value (each on new line)
	var parts []string
	for _, key := range keys {
		parts = append(parts, key+"="+values.Get(key))
	}

	return strings.Join(parts, "\n")
}

// hmacSHA256 computes HMAC-SHA256.
func hmacSHA256(key, msg []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(msg)
	return mac.Sum(nil)
}

// HMACSHA256Hex returns hex-encoded HMAC-SHA256 (exported for testing).
func HMACSHA256Hex(key, msg []byte) string {
	return hex.EncodeToString(hmacSHA256(key, msg))
}

// BuildTestDataCheckString is exported for test usage.
func BuildTestDataCheckString(values url.Values) string {
	return buildDataCheckString(values)
}
