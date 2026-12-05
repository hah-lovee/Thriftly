package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	shipment "github.com/hah-lovee/Thriftly/internal/shipment"
	pgxpool "github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// MustPgPool returns the test database pool.
// URL берётся из переменной окружения TEST_DATABASE_URL (AGENTS.md, раздел 5).
// Если переменная не задана или база недоступна — возвращает nil, тесты скипаются.
func MustPgPool() *pgxpool.Pool {
	ctx := context.Background()

	testDatabaseURL := os.Getenv("TEST_DATABASE_URL")
	if testDatabaseURL == "" {
		return nil
	}

	pg, err := pgxpool.New(ctx, testDatabaseURL)
	if err != nil {
		return nil
	}

	if err := pg.Ping(ctx); err != nil {
		pg.Close()
		return nil
	}

	return pg
}

func TestCreateShipment(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("test database is not available")
		return
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := "550e8400-e29b-41d4-a716-446655440061"

	now := time.Now().UTC()
	sh, err := shipment.New(shipment.ID(shipmentID), now)
	require.NoError(t, err)

	defer func() {
		_, _ = pg.Exec(ctx,
			`DELETE FROM shipments WHERE id = $1`,
			shipmentID,
		)
	}()

	err = s.CreateShipment(ctx, sh)
	require.NoError(t, err)

	var exists int
	err = pg.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM shipments
		WHERE id = $1
	`, shipmentID).Scan(&exists)

	require.NoError(t, err)
	require.Equal(t, 1, exists)
}

// Повторная вставка завоза с тем же id нарушает первичный ключ —
// операция должна вернуть ошибку, а не перезаписать существующий завоз.
func TestCreateShipment_DuplicateID(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer s.pg.Close()

	now := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	sh, err := shipment.New(shipment.ID("550e8400-e29b-41d4-a716-446655440071"), now)
	require.NoError(t, err)

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	require.NoError(t, s.CreateShipment(ctx, sh))

	// Дубликат PK (23505) должен превращаться в распознанную доменную ошибку,
	// чтобы writeError мог отдать 409, а не 500.
	err = s.CreateShipment(ctx, sh)
	require.ErrorIs(t, err, ErrShipmentAlreadyExists)
}

// Примечание: прежние TestCreateShipmentWithDuplicateName,
// TestCreateShipmentWithExistingProductBinding и
// TestCreateShipmentWithNonExistentProduct удалены: в схеме нет колонки name
// у shipments и нет FK «завоз → товар», поэтому они проверяли невозможное
// и падали на свежей базе (не-UUID идентификаторы, require.Error на валидную
// вставку). Реальные сценарии ограничений покрыты здесь и в products_test.go.
