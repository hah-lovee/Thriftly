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

func NewUsersPool(pg *pgxpool.Pool) *Users {
	return &Users{pg: pg}
}

func (u Users) GetOrCreateByTelegramID(ctx context.Context, telegramID int64, newID user.ID) (*user.User, error) {
	var id user.ID
	var admin bool
	err := u.pg.QueryRow(ctx, `
		INSERT INTO users (id, telegram_id)
		VALUES ($1, $2)
		ON CONFLICT (telegram_id) DO UPDATE
			SET telegram_id = EXCLUDED.telegram_id
		RETURNING id::text, admin;`,
		string(newID), telegramID,
	).Scan(&id, &admin)
	if err != nil {
		return nil, fmt.Errorf("get or create user: %w", err)
	}

	return user.RestoreUser(id, admin), nil
}
