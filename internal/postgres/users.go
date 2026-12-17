package postgres

import (
	"context"
	"fmt"

	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Users struct {
	pg *pgxpool.Pool
}

func NewUsers(pg *pgxpool.Pool) *Users {
	return &Users{pg: pg}
}

func (u Users) GetOrCreateByTelegramID(ctx context.Context, telegramID int64, username string, newID user.ID) (*user.User, error) {
	var id user.ID
	var admin bool
	err := u.pg.QueryRow(ctx, `
		INSERT INTO users (id, telegram_id, username)
		VALUES ($1, $2, NULLIF($3, ''))
		ON CONFLICT (telegram_id) DO UPDATE
			SET telegram_id = EXCLUDED.telegram_id,
			username = COALESCE(NULLIF(EXCLUDED.username, ''), users.username)
		RETURNING id::text, admin;`,
		string(newID), telegramID, username,
	).Scan(&id, &admin)
	if err != nil {
		return nil, fmt.Errorf("get or create user: %w", err)
	}

	return user.RestoreUser(id, admin), nil
}
