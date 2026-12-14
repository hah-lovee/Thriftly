package postgres

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// uniqueTelegramID генерирует уникальный положительный telegram_id:
// колонка users.telegram_id имеет ограничение UNIQUE NOT NULL,
// фиксированные значения ломали бы -count=20 и повторные прогоны.
func uniqueTelegramID() int64 {
	u := uuid.New()
	return int64(binary.BigEndian.Uint64(u[:8]) & (1<<63 - 1))
}

// cleanupBookingFixture удаляет подготовленные данные в порядке,
// обратном внешним ключам: bookings -> products -> users -> shipments.
// Все ID известны до создания сущностей, поэтому defer можно
// регистрировать сразу — при падении на середине подготовки
// данные не утекут и -count=20 останется независимым от порядка.
func cleanupBookingFixture(ctx context.Context, pg *pgxpool.Pool, shipmentID, productID, userID string) {
	_, _ = pg.Exec(ctx, `DELETE FROM bookings WHERE product_id = $1`, productID)
	_, _ = pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
	_, _ = pg.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	_, _ = pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, shipmentID)
}

// insertBooking вставляет бронь напрямую в БД, минуя домен:
// нужна бронь с заданным статусом и дедлайном (просроченная,
// ровно в дедлайн), которую NewBooking создать не позволяет.
func insertBooking(t *testing.T, ctx context.Context, s *Shop, id, productID, userID, status string, deadline time.Time) {
	t.Helper()

	_, err := s.pg.Exec(ctx, `
		INSERT INTO bookings (id, product_id, user_id, status, deadline)
		VALUES ($1, $2, $3, $4, $5)
	`, id, productID, userID, status, deadline)
	require.NoError(t, err)
}

// insertSoldProduct вставляет товар с is_sold=true напрямую в БД —
// как в TestGetProduct_SoldProduct: доменный способ продать товар
// в репозитории отсутствует.
func insertSoldProduct(t *testing.T, ctx context.Context, s *Shop, id, shipmentID string) {
	t.Helper()

	_, err := s.pg.Exec(ctx, `
		INSERT INTO products (id, name, price_kopecks, production, description, is_sold, shipment_id)
		VALUES ($1, 'Sold Product', 1500, 'Zara', 'sold item', true, $2)
	`, id, shipmentID)
	require.NoError(t, err)
}

// countBookings возвращает число броней товара — для проверки,
// что отклонённая попытка не оставила строку.
func countBookings(t *testing.T, ctx context.Context, s *Shop, productID string) int {
	t.Helper()

	var n int
	err := s.pg.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM bookings
		WHERE product_id = $1
	`, productID).Scan(&n)
	require.NoError(t, err)
	return n
}

// bookingStatus читает текущий статус брони из БД.
func bookingStatus(t *testing.T, ctx context.Context, s *Shop, id string) string {
	t.Helper()

	var status string
	err := s.pg.QueryRow(ctx, `
		SELECT status
		FROM bookings
		WHERE id = $1
	`, id).Scan(&status)
	require.NoError(t, err)
	return status
}

// Счастливый путь: свободный товар бронируется, после чего
// GetProduct показывает активную бронь, а вычисляемый статус
// товара — ProductBooked.
func TestCreateBookingIfFree_HappyPath(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userID := uuid.NewString()
	defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

	sh := createTestShipment(t, ctx, s, shipmentID)
	pp := createTestProduct(t, ctx, s, productID, sh.ID())
	createTestUser(t, ctx, s, userID, uniqueTelegramID())

	// Секундная точность: timestamptz хранит микросекунды,
	// усечение наносекунд не должно влиять на сравнение
	// (как в TestGetProduct_BookingBoundary).
	now := time.Now().UTC().Truncate(time.Second)

	b, err := product.NewBooking(
		product.BookingID(uuid.NewString()),
		pp.ID(),
		user.ID(userID),
		now.Add(24*time.Hour),
		now,
	)
	require.NoError(t, err)

	require.NoError(t, s.CreateBookingIfFree(ctx, b, now))

	got, err := s.GetProduct(ctx, pp.ID(), now)
	require.NoError(t, err)
	require.True(t, got.HasActiveBooking, "после брони товар должен иметь активную бронь")
	require.Equal(t, product.ProductBooked, got.Product.Status(got.HasActiveBooking))

	// Ровно одна строка брони, созданная со статусом pending.
	require.Equal(t, 1, countBookings(t, ctx, s, productID))
	require.Equal(t, "pending", bookingStatus(t, ctx, s, string(b.ID())))
}

// Товар не существует — ErrProductNotFound, вставка не выполняется.
func TestCreateBookingIfFree_ProductNotFound(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	// Ни товар, ни пользователь в БД не создаются:
	// SELECT ... FOR UPDATE падает раньше любых вставок.
	missingProductID := uuid.NewString()
	now := time.Now().UTC().Truncate(time.Second)

	b, err := product.NewBooking(
		product.BookingID(uuid.NewString()),
		product.ProductID(missingProductID),
		user.ID(uuid.NewString()),
		now.Add(time.Hour),
		now,
	)
	require.NoError(t, err)

	err = s.CreateBookingIfFree(ctx, b, now)
	require.ErrorIs(t, err, product.ErrProductNotFound)
}

// Проданный товар нельзя забронировать: ErrProductAlreadySold,
// строка брони не появляется.
func TestCreateBookingIfFree_ProductSold(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userID := uuid.NewString()
	defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

	sh := createTestShipment(t, ctx, s, shipmentID)
	insertSoldProduct(t, ctx, s, productID, string(sh.ID()))
	createTestUser(t, ctx, s, userID, uniqueTelegramID())

	now := time.Now().UTC().Truncate(time.Second)

	b, err := product.NewBooking(
		product.BookingID(uuid.NewString()),
		product.ProductID(productID),
		user.ID(userID),
		now.Add(24*time.Hour),
		now,
	)
	require.NoError(t, err)

	err = s.CreateBookingIfFree(ctx, b, now)
	require.ErrorIs(t, err, product.ErrProductAlreadySold)

	// Ошибка должна оставить хранилище без новых строк броней.
	require.Equal(t, 0, countBookings(t, ctx, s, productID))
}

// Уже есть активная pending-бронь: вторая попытка получает
// ErrProductAlreadyBooked и не добавляет строку.
func TestCreateBookingIfFree_AlreadyBooked(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userID := uuid.NewString()
	defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

	sh := createTestShipment(t, ctx, s, shipmentID)
	pp := createTestProduct(t, ctx, s, productID, sh.ID())
	createTestUser(t, ctx, s, userID, uniqueTelegramID())

	now := time.Now().UTC().Truncate(time.Second)

	existingBookingID := uuid.NewString()
	insertBooking(t, ctx, s, existingBookingID, productID, userID, "pending", now.Add(time.Hour))

	b, err := product.NewBooking(
		product.BookingID(uuid.NewString()),
		pp.ID(),
		user.ID(userID),
		now.Add(24*time.Hour),
		now,
	)
	require.NoError(t, err)

	err = s.CreateBookingIfFree(ctx, b, now)
	require.ErrorIs(t, err, product.ErrProductAlreadyBooked)

	// Вторая строка не появилась: только исходная бронь.
	require.Equal(t, 1, countBookings(t, ctx, s, productID))
}

// Просроченная бронь закрывается при новой попытке: новая бронь
// создаётся, старая строка получает статус expired.
func TestCreateBookingIfFree_ExpiredBookingReleases(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userID := uuid.NewString()
	defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

	sh := createTestShipment(t, ctx, s, shipmentID)
	pp := createTestProduct(t, ctx, s, productID, sh.ID())
	createTestUser(t, ctx, s, userID, uniqueTelegramID())

	now := time.Now().UTC().Truncate(time.Second)

	expiredBookingID := uuid.NewString()
	insertBooking(t, ctx, s, expiredBookingID, productID, userID, "pending", now.Add(-time.Second))

	b, err := product.NewBooking(
		product.BookingID(uuid.NewString()),
		pp.ID(),
		user.ID(userID),
		now.Add(24*time.Hour),
		now,
	)
	require.NoError(t, err)

	require.NoError(t, s.CreateBookingIfFree(ctx, b, now))

	// Старая строка не удаляется, а помечается expired — история сохраняется.
	require.Equal(t, "expired", bookingStatus(t, ctx, s, expiredBookingID))

	// Ровно одна активная бронь — новая.
	require.Equal(t, 1, countBookings(t, ctx, s, productID))
	require.Equal(t, "pending", bookingStatus(t, ctx, s, string(b.ID())))
}

// Граница дедлайна: бронь с deadline == now ещё активна
// (deadline >= now), поэтому новая бронь отвергается.
func TestCreateBookingIfFree_DeadlineBoundary(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userID := uuid.NewString()
	defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

	sh := createTestShipment(t, ctx, s, shipmentID)
	pp := createTestProduct(t, ctx, s, productID, sh.ID())
	createTestUser(t, ctx, s, userID, uniqueTelegramID())

	// Секундная точность: timestamptz хранит микросекунды,
	// усечение гарантирует точное равенство deadline == now.
	now := time.Now().UTC().Truncate(time.Second)

	existingBookingID := uuid.NewString()
	insertBooking(t, ctx, s, existingBookingID, productID, userID, "pending", now)

	b, err := product.NewBooking(
		product.BookingID(uuid.NewString()),
		pp.ID(),
		user.ID(userID),
		now.Add(24*time.Hour),
		now,
	)
	require.NoError(t, err)

	// Ровно в дедлайн бронь ещё активна — вторая бронь отклоняется.
	err = s.CreateBookingIfFree(ctx, b, now)
	require.ErrorIs(t, err, product.ErrProductAlreadyBooked)

	require.Equal(t, 1, countBookings(t, ctx, s, productID))
}

// Rollback транзакции: товар продан и есть просроченная pending-бронь.
// CreateBookingIfFree возвращает ErrProductAlreadySold, при этом
// UPDATE, закрывающий просроченные брони, выполненный до проверки
// продажи, откатывается вместе с транзакцией: старая бронь
// остаётся в статусе pending.
func TestCreateBookingIfFree_RollbackKeepsExpiredBooking(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userID := uuid.NewString()
	defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

	sh := createTestShipment(t, ctx, s, shipmentID)
	insertSoldProduct(t, ctx, s, productID, string(sh.ID()))
	createTestUser(t, ctx, s, userID, uniqueTelegramID())

	now := time.Now().UTC().Truncate(time.Second)

	expiredBookingID := uuid.NewString()
	insertBooking(t, ctx, s, expiredBookingID, productID, userID, "pending", now.Add(-time.Second))

	b, err := product.NewBooking(
		product.BookingID(uuid.NewString()),
		product.ProductID(productID),
		user.ID(userID),
		now.Add(24*time.Hour),
		now,
	)
	require.NoError(t, err)

	err = s.CreateBookingIfFree(ctx, b, now)
	require.ErrorIs(t, err, product.ErrProductAlreadySold)

	// Откат транзакции: просроченная бронь не переведена в expired.
	require.Equal(t, "pending", bookingStatus(t, ctx, s, expiredBookingID),
		"UPDATE просроченных броней должен откатиться вместе с транзакцией")

	// Новая бронь не вставилась: только исходная строка.
	require.Equal(t, 1, countBookings(t, ctx, s, productID))
}

// raceTestPool создаёт пул с MaxConns = 100, чтобы все горутины
// получили соединение одновременно. Дефолтные ~4 соединения
// очередизировали бы горутины: тест остался бы корректным,
// но перестал бы проверять конкурентность.
func raceTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	cfg, err := pgxpool.ParseConfig(url)
	require.NoError(t, err)
	cfg.MaxConns = 100

	pg, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)

	if err := pg.Ping(context.Background()); err != nil {
		pg.Close()
		t.Skip("test database is not available")
	}
	return pg
}

// Главный тест конкурентного бронирования: 100 горутин бронируют
// один товар с одновременным стартом через барьер. Ровно одна
// попытка успешна, остальные получают ErrProductAlreadyBooked;
// в хранилище остаётся ровно одна бронь.
// Атомарность обеспечивают PostgreSQL, транзакция с SELECT ... FOR UPDATE
// и частичный уникальный индекс uq_bookings_product_active.
func TestCreateBookingIfFree_Race(t *testing.T) {
	ctx := context.Background()
	pg := raceTestPool(t)
	defer pg.Close()

	s := &Shop{pg: pg}

	shipmentID := uuid.NewString()
	productID := uuid.NewString()
	userID := uuid.NewString()
	defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

	sh := createTestShipment(t, ctx, s, shipmentID)
	pp := createTestProduct(t, ctx, s, productID, sh.ID())
	// Уникальность гонки — по товару, один общий пользователь достаточен.
	createTestUser(t, ctx, s, userID, uniqueTelegramID())

	now := time.Now().UTC().Truncate(time.Second)
	deadline := now.Add(24 * time.Hour)

	const goroutines = 100
	start := make(chan struct{})
	results := make(chan error, goroutines)

	var ready, done sync.WaitGroup
	for range goroutines {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			ready.Done()
			<-start

			b, err := product.NewBooking(
				product.BookingID(uuid.NewString()),
				pp.ID(),
				user.ID(userID),
				deadline,
				now,
			)
			if err != nil {
				results <- fmt.Errorf("NewBooking: %w", err)
				return
			}
			results <- s.CreateBookingIfFree(ctx, b, now)
		}()
	}

	// Барьер: открываем старт только когда все горутины дошли
	// до <-start, чтобы попытки начались максимально одновременно.
	ready.Wait()
	close(start)
	done.Wait()
	close(results)

	var (
		success   int
		bookedErr int
		other     []error
	)
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, product.ErrProductAlreadyBooked):
			bookedErr++
		default:
			other = append(other, err)
		}
	}

	// Никакие другие ошибки не допустимы — выводим фактические.
	for _, err := range other {
		t.Errorf("unexpected error: %v", err)
	}

	require.Equal(t, 1, success, "ровно одна попытка должна создать бронь")
	require.Equal(t, goroutines-1, bookedErr,
		"остальные попытки должны получить ErrProductAlreadyBooked")

	// В хранилище ровно одна бронь на товар.
	require.Equal(t, 1, countBookings(t, ctx, s, productID))
}
