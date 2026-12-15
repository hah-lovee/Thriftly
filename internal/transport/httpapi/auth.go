package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/hah-lovee/Thriftly/internal/user"
)

type Identity struct {
	TelegramID int64
	Username   string
}

type Principal struct {
	userID  user.ID
	isAdmin bool
}

func newPrincipal(u *user.User) Principal {
	return Principal{userID: u.ID(), isAdmin: u.Admin()}
}

type Authenticator interface {
	RecognizeUser(*http.Request) (*Identity, error)
}

type DevAuthenticator struct{}

var _ Authenticator = DevAuthenticator{}

func (a DevAuthenticator) RecognizeUser(req *http.Request) (*Identity, error) {

	id := req.Header.Get("X-Telegram-ID")
	username := strings.TrimSpace(req.Header.Get("X-Telegram-Username"))

	number, err := strconv.ParseInt(id, 10, 64)
	if err != nil || number <= 0 {
		return nil, fmt.Errorf("%w: wrong telegram id", ErrUnauthorized)
	}

	return &Identity{TelegramID: number, Username: username}, nil
}

type UserStore interface {
	GetOrCreateByTelegramID(ctx context.Context, telegramID int64, username string, newID user.ID) (*user.User, error)
}
