package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

const testTelegramID = int64(990000000001)

// usernameOf читает username напрямую из БД. user.User username
// не возвращает (нужен только админскому ListBookings через JOIN),
// поэтому доменная сущность здесь проверить его не может.
// COALESCE(NOT NULL): пустое имя и NULL для тестов эквивалентны.
func usernameOf(t *testing.T, ctx context.Context, pg *pgxpool.Pool, telegramID int64) string {
	t.Helper()

	var got string
	err := pg.QueryRow(ctx, `
		SELECT COALESCE(username, '')
		FROM users
		WHERE telegram_id = $1
	`, telegramID).Scan(&got)
	require.NoError(t, err)
	return got
}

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
	got, err := u.GetOrCreateByTelegramID(ctx, testTelegramID, "", firstID)
	require.NoError(t, err)
	require.Equal(t, firstID, got.ID())
	require.False(t, got.Admin())

	// Второе обращение с другим новым id: возвращается прежний id,
	// второй пользователь не создаётся.
	secondID := user.ID("550e8400-e29b-41d4-a716-446655440081")
	got, err = u.GetOrCreateByTelegramID(ctx, testTelegramID, "", secondID)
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
	_, err := u.GetOrCreateByTelegramID(ctx, testTelegramID, "", firstID)
	require.NoError(t, err)

	_, err = pg.Exec(ctx, `UPDATE users SET admin = true WHERE telegram_id = $1`, testTelegramID)
	require.NoError(t, err)

	got, err := u.GetOrCreateByTelegramID(ctx, testTelegramID, "", firstID)
	require.NoError(t, err)
	require.True(t, got.Admin())
}

// Семантика обновления username (задана SQL-выражением
// COALESCE(NULLIF(EXCLUDED.username, ''), users.username)):
//   - непустое имя при первом обращении сохраняется;
//   - пустое имя при повторном обращении НЕ затирает существующее;
//   - новое непустое имя обновляет существующее.
func TestGetOrCreateByTelegramID_Username(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	u := NewUsers(pg)

	// Уникальный telegram_id на прогон: колонка UNIQUE,
	// фиксированное значение сломало бы -count=20.
	telegramID := uniqueTelegramID()
	newID := user.ID(uuid.NewString())

	defer func() {
		_, _ = pg.Exec(ctx, `DELETE FROM users WHERE telegram_id = $1`, telegramID)
	}()

	// Первое обращение: имя сохраняется.
	_, err := u.GetOrCreateByTelegramID(ctx, telegramID, "alice", newID)
	require.NoError(t, err)
	require.Equal(t, "alice", usernameOf(t, ctx, pg, telegramID))

	// Повторное обращение без имени: существующее имя не затирается.
	_, err = u.GetOrCreateByTelegramID(ctx, telegramID, "", newID)
	require.NoError(t, err)
	require.Equal(t, "alice", usernameOf(t, ctx, pg, telegramID),
		"пустой username не должен перезаписывать сохранённое имя")

	// Повторное обращение с новым именем: имя обновляется.
	_, err = u.GetOrCreateByTelegramID(ctx, telegramID, "alice_new", newID)
	require.NoError(t, err)
	require.Equal(t, "alice_new", usernameOf(t, ctx, pg, telegramID))

	// id пользователя при обновлении не меняется: тот же upsert
	// возвращает прежний id, а не сгенерированный заново.
	got, err := u.GetOrCreateByTelegramID(ctx, telegramID, "alice_new", user.ID(uuid.NewString()))
	require.NoError(t, err)
	require.Equal(t, newID, got.ID())
}

// Первое обращение без имени: username не обязан быть заполнен,
// пользователь создаётся с пустым именем и не падает.
func TestGetOrCreateByTelegramID_UsernameEmptyFirstCall(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	u := NewUsers(pg)

	telegramID := uniqueTelegramID()

	defer func() {
		_, _ = pg.Exec(ctx, `DELETE FROM users WHERE telegram_id = $1`, telegramID)
	}()

	got, err := u.GetOrCreateByTelegramID(ctx, telegramID, "", user.ID(uuid.NewString()))
	require.NoError(t, err)
	require.NotEmpty(t, got.ID())
	require.Equal(t, "", usernameOf(t, ctx, pg, telegramID))
}

// Username с пробелами по краям обрезается в Authenticator;
// репозиторий получает уже чистое значение. Здесь проверяем,
// что репозиторий сохраняет переданное имя как есть.
func TestGetOrCreateByTelegramID_UsernameStoredAsIs(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	u := NewUsers(pg)

	telegramID := uniqueTelegramID()

	defer func() {
		_, _ = pg.Exec(ctx, `DELETE FROM users WHERE telegram_id = $1`, telegramID)
	}()

	_, err := u.GetOrCreateByTelegramID(ctx, telegramID, "bob", user.ID(uuid.NewString()))
	require.NoError(t, err)
	require.Equal(t, "bob", usernameOf(t, ctx, pg, telegramID))
}
