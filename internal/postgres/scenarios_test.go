package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shop"
	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/stretchr/testify/require"
)

// Цепочка «трёх главных сценариев» из плана дня 9 — сквозной прогон
// сервиса над реальным PostgreSQL.
//
// Доменные ошибки транслируются в HTTP-коды в httpapi.writeError:
//   - shop.ErrBookingNotOwner                      → 403 forbidden
//   - product.ErrBookingInvalidStatusTransition    → 409 booking_invalid_status_transition
//   - product.ErrBookingDeadlinePassed             → 409 booking_deadline_passed
//
// Тесты HTTP handlers вне MVP, поэтому проверяем доменный контракт —
// маппинг в коды зафиксирован в writeError и покрыт его ветками.
func TestBookingLifecycleScenarios(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	repo := &Shop{pg: pg}
	svc := shop.NewService(repo, nil, 24*time.Hour)

	now := time.Now().UTC().Truncate(time.Second)

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userAID := uuid.NewString()
	userBID := uuid.NewString()

	defer func() {
		_, _ = pg.Exec(ctx, `DELETE FROM bookings WHERE product_id = $1`, productID)
		_, _ = pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = pg.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{userAID, userBID})
		_, _ = pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, shipmentID)
	}()

	sh := createTestShipment(t, ctx, repo, shipmentID)
	pp := createTestProduct(t, ctx, repo, productID, sh.ID())
	createTestUser(t, ctx, repo, userAID, uniqueTelegramID())
	createTestUser(t, ctx, repo, userBID, uniqueTelegramID())

	// 1. UserA бронирует товар: pending, deadline ≈ now + 24h,
	// id — непустой валидный UUID (его генерирует сервис).
	b, err := svc.Book(ctx, user.ID(userAID), pp.ID())
	require.NoError(t, err)
	require.Equal(t, product.BookingPending, b.Status())

	_, parseErr := uuid.Parse(string(b.ID()))
	require.NoError(t, parseErr, "id брони должен быть валидным UUID")

	require.False(t, b.Deadline().Before(now.Add(23*time.Hour)),
		"deadline должен быть примерно now + 24h (не раньше)")
	require.False(t, b.Deadline().After(now.Add(25*time.Hour)),
		"deadline должен быть примерно now + 24h (не позже)")

	// 2. UserB (не владелец) отменяет бронь UserA → ErrBookingNotOwner (403).
	_, err = svc.Cancel(ctx, user.ID(userBID), b.ID())
	require.ErrorIs(t, err, shop.ErrBookingNotOwner)

	// Отмена чужой бронью не изменила статус.
	require.Equal(t, "pending", bookingStatus(t, ctx, repo, string(b.ID())))

	// 3. Админ подтверждает бронь → confirmed.
	confirmed, err := svc.Confirm(ctx, b.ID())
	require.NoError(t, err)
	require.Equal(t, product.BookingConfirmed, confirmed.Status())

	// 4. Повторное подтверждение → ErrBookingInvalidStatusTransition (409).
	_, err = svc.Confirm(ctx, b.ID())
	require.ErrorIs(t, err, product.ErrBookingInvalidStatusTransition)

	// 5. Владелец отменяет свою подтверждённую бронь → cancelled.
	cancelled, err := svc.Cancel(ctx, user.ID(userAID), b.ID())
	require.NoError(t, err)
	require.Equal(t, product.BookingCancelled, cancelled.Status())

	// 6. Просроченную подтвердить нельзя → ErrBookingDeadlinePassed (409).
	// Бронь с прошедшим дедлайном вставляем SQL-ом: NewBooking
	// такое не позволяет, а в базе такие строки появляются
	// естественным образом — когда дедлайн истекает сам.
	expiredID := uuid.NewString()
	insertBooking(t, ctx, repo, expiredID, productID, userAID, "pending", now.Add(-time.Hour))

	_, err = svc.Confirm(ctx, product.BookingID(expiredID))
	require.ErrorIs(t, err, product.ErrBookingDeadlinePassed)

	// Статус просроченной не изменился.
	require.Equal(t, "pending", bookingStatus(t, ctx, repo, expiredID))
}
