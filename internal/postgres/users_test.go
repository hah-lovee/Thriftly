package postgres

import (
	"context"
	"testing"

	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/stretchr/testify/require"
)

const testTelegramID = int64(990000000001)

// GetOrCreateByTelegramID создаёт пользователя при первом вызове
// и возвращает существующего при повторном (идемпотентно).
func TestGetOrCreateByTelegramID(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	u := NewUsers(pg)

	defer func() {
		_, _ = pg.Exec(ctx, `DELETE FROM users WHERE telegram_id = $1`, testTelegramID)
	}()

	firstID := user.ID("550e8400-e29b-41d4-a716-446655440080")

	// Первое обращение: пользователь создаётся, админом не является.
	got, err := u.GetOrCreateByTelegramID(ctx, testTelegramID, firstID)
	require.NoError(t, err)
	require.Equal(t, firstID, got.ID())
	require.False(t, got.Admin())

	// Второе обращение с другим новым id: возвращается прежний id,
	// второй пользователь не создаётся.
	secondID := user.ID("550e8400-e29b-41d4-a716-446655440081")
	got, err = u.GetOrCreateByTelegramID(ctx, testTelegramID, secondID)
	require.NoError(t, err)
	require.Equal(t, firstID, got.ID())
}

// Флаг админа приходит из базы: назначенного админа upsert не сбрасывает.
func TestGetOrCreateByTelegramID_AdminFlag(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	u := NewUsers(pg)

	defer func() {
		_, _ = pg.Exec(ctx, `DELETE FROM users WHERE telegram_id = $1`, testTelegramID)
	}()

	firstID := user.ID("550e8400-e29b-41d4-a716-446655440082")
	_, err := u.GetOrCreateByTelegramID(ctx, testTelegramID, firstID)
	require.NoError(t, err)

	_, err = pg.Exec(ctx, `UPDATE users SET admin = true WHERE telegram_id = $1`, testTelegramID)
	require.NoError(t, err)

	got, err := u.GetOrCreateByTelegramID(ctx, testTelegramID, firstID)
	require.NoError(t, err)
	require.True(t, got.Admin())
}
