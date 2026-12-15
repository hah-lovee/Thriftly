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
	"github.com/hah-lovee/Thriftly/internal/shop"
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

	// Строк всего две: старая (expired) и новая (pending).
	require.Equal(t, 2, countBookings(t, ctx, s, productID),
		"история сохраняется: просроченная бронь остаётся строкой в базе")
	require.Equal(t, "pending", bookingStatus(t, ctx, s, string(b.ID())))

	// Активная (pending/confirmed) — ровно одна: новая.
	var active int
	err = s.pg.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM bookings
		WHERE product_id = $1 AND status IN ('pending', 'confirmed')
	`, productID).Scan(&active)
	require.NoError(t, err)
	require.Equal(t, 1, active, "активная бронь на товар ровно одна")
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

// insertUserWithUsername вставляет пользователя с опциональным username:
// пустая строка сохраняется как NULL (users.username nullable) —
// контракт 3.3 допускает отсутствие имени, JOIN должен отдавать NULL.
func insertUserWithUsername(t *testing.T, ctx context.Context, s *Shop, id string, telegramID int64, username string) {
	t.Helper()

	_, err := s.pg.Exec(ctx, `
		INSERT INTO users (id, telegram_id, username)
		VALUES ($1, $2, NULLIF($3, ''))
	`, id, telegramID, username)
	require.NoError(t, err)
}

// ListBookings: JOIN броней с пользователями и товарами, фильтры
// по пользователю и статусу, сортировка по deadline, hasMore,
// флаг has_active_booking и username = NULL.
func TestListBookings(t *testing.T) {
	ctx := context.Background()
	pg := MustPgPool()

	if pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer pg.Close()

	s := &Shop{pg: pg}

	now := time.Now().UTC().Truncate(time.Second)

	shipmentID := uuid.NewString()
	p1ID, p2ID, p3ID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	uaID, ubID := uuid.NewString(), uuid.NewString()

	defer func() {
		_, _ = pg.Exec(ctx, `DELETE FROM bookings WHERE product_id = ANY($1)`, []string{p1ID, p2ID, p3ID})
		_, _ = pg.Exec(ctx, `DELETE FROM products WHERE id = ANY($1)`, []string{p1ID, p2ID, p3ID})
		_, _ = pg.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []string{uaID, ubID})
		_, _ = pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, shipmentID)
	}()

	sh := createTestShipment(t, ctx, s, shipmentID)
	createTestProduct(t, ctx, s, p1ID, sh.ID())
	createTestProduct(t, ctx, s, p2ID, sh.ID())
	createTestProduct(t, ctx, s, p3ID, sh.ID())

	// UA с именем, UB без (username = NULL).
	insertUserWithUsername(t, ctx, s, uaID, uniqueTelegramID(), "alice")
	insertUserWithUsername(t, ctx, s, ubID, uniqueTelegramID(), "")

	// B1: UA, P1, pending, далёкий дедлайн. B2: UA, P2, pending, близкий.
	// B3: UB, P3, expired, в прошлом. Три разных товара: частичный
	// уникальный индекс запрещает две активные брони на один товар.
	b1ID := uuid.NewString()
	insertBooking(t, ctx, s, b1ID, p1ID, uaID, "pending", now.Add(30*time.Hour))
	b2ID := uuid.NewString()
	insertBooking(t, ctx, s, b2ID, p2ID, uaID, "pending", now.Add(2*time.Hour))
	b3ID := uuid.NewString()
	insertBooking(t, ctx, s, b3ID, p3ID, ubID, "expired", now.Add(-time.Hour))

	t.Run("empty result for user without bookings", func(t *testing.T) {
		missing := user.ID(uuid.NewString())
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  10,
			Offset: 0,
			UserID: &missing,
		}, now)

		require.NoError(t, err, "пустой результат не должен быть ошибкой сканирования")
		require.NotNil(t, got.Items, "массив не должен быть nil (контракт)")
		require.Empty(t, got.Items)
		require.False(t, got.HasMore)
	})

	t.Run("filter by UserID returns only that user's bookings", func(t *testing.T) {
		uidA := user.ID(uaID)
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  10,
			Offset: 0,
			UserID: &uidA,
		}, now)

		require.NoError(t, err)
		require.Len(t, got.Items, 2)
		gotIDs := []product.BookingID{
			got.Items[0].Booking.ID(),
			got.Items[1].Booking.ID(),
		}
		require.Contains(t, gotIDs, product.BookingID(b1ID))
		require.Contains(t, gotIDs, product.BookingID(b2ID))
		require.NotContains(t, gotIDs, product.BookingID(b3ID), "чужая бронь не должна попасть в выборку")
	})

	t.Run("filter by status=pending excludes expired", func(t *testing.T) {
		pending := product.BookingPending
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  10,
			Offset: 0,
			Status: &pending,
		}, now)

		require.NoError(t, err)
		require.Len(t, got.Items, 2)
		for _, item := range got.Items {
			require.Equal(t, product.BookingPending, item.Booking.Status())
		}
	})

	t.Run("DeadlineDescending puts larger deadline first", func(t *testing.T) {
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:              10,
			Offset:             0,
			DeadlineDescending: true,
		}, now)

		require.NoError(t, err)
		require.Len(t, got.Items, 3)
		require.Equal(t, product.BookingID(b1ID), got.Items[0].Booking.ID(), "самый дальний deadline — первым")
		require.Equal(t, product.BookingID(b2ID), got.Items[1].Booking.ID())
		require.Equal(t, product.BookingID(b3ID), got.Items[2].Booking.ID())
	})

	t.Run("ascending order puts closest deadline first", func(t *testing.T) {
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  10,
			Offset: 0,
		}, now)

		require.NoError(t, err)
		require.Len(t, got.Items, 3)
		require.Equal(t, product.BookingID(b3ID), got.Items[0].Booking.ID(), "срочные (админская лента) — первыми")
	})

	t.Run("HasMore with Limit=1 and two records", func(t *testing.T) {
		uidA := user.ID(uaID)
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  1,
			Offset: 0,
			UserID: &uidA,
		}, now)

		require.NoError(t, err)
		require.Len(t, got.Items, 1)
		require.True(t, got.HasMore, "у UA две брони, limit=1 — должна быть следующая страница")
	})

	t.Run("has_active_booking reflects product state", func(t *testing.T) {
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  10,
			Offset: 0,
		}, now)

		require.NoError(t, err)
		byBookingID := make(map[product.BookingID]shop.BookingListItem, len(got.Items))
		for _, item := range got.Items {
			byBookingID[item.Booking.ID()] = item
		}

		// P1: активная pending-бронь B1 → флаг true.
		require.True(t, byBookingID[product.BookingID(b1ID)].Product.HasActiveBooking)

		// P3: только просроченная B3 → флаг false.
		require.False(t, byBookingID[product.BookingID(b3ID)].Product.HasActiveBooking)
	})

	t.Run("username NULL scans as nil", func(t *testing.T) {
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  10,
			Offset: 0,
		}, now)

		require.NoError(t, err)
		byBookingID := make(map[product.BookingID]shop.BookingListItem, len(got.Items))
		for _, item := range got.Items {
			byBookingID[item.Booking.ID()] = item
		}

		// UB без username: *string = nil ↔ JSON null (контракт 3.3).
		require.Nil(t, byBookingID[product.BookingID(b3ID)].User.Username)

		// UA с именем: значение на месте.
		require.NotNil(t, byBookingID[product.BookingID(b1ID)].User.Username)
		require.Equal(t, "alice", *byBookingID[product.BookingID(b1ID)].User.Username)
	})

	t.Run("product fields come through the JOIN", func(t *testing.T) {
		got, err := s.ListBookings(ctx, shop.BookingFilter{
			Limit:  10,
			Offset: 0,
		}, now)

		require.NoError(t, err)
		byBookingID := make(map[product.BookingID]shop.BookingListItem, len(got.Items))
		for _, item := range got.Items {
			byBookingID[item.Booking.ID()] = item
		}

		b1 := byBookingID[product.BookingID(b1ID)]
		require.Equal(t, "Test Product", b1.Product.Product.Name())
		require.Equal(t, int64(1000), b1.Product.Product.PriceKopecks())
		// Статус вычисляется, а не хранится: активная бронь → booked.
		require.Equal(t, product.ProductBooked,
			b1.Product.Product.Status(b1.Product.HasActiveBooking))

		// Просроченный товар без активной брони — доступен.
		b3 := byBookingID[product.BookingID(b3ID)]
		require.Equal(t, product.ProductAvailable,
			b3.Product.Product.Status(b3.Product.HasActiveBooking))
	})
}

// UpdateBooking: ошибка изменяемой функции откатывает транзакцию;
// несуществующий id даёт доменную ErrBookingNotFound (HTTP 404), а не панику.
func TestUpdateBooking(t *testing.T) {
	t.Run("fn error rolls back transaction", func(t *testing.T) {
		ctx := context.Background()
		pg := MustPgPool()

		if pg == nil {
			t.Skip("TEST_DATABASE_URL is not set")
		}
		defer pg.Close()

		s := &Shop{pg: pg}

		now := time.Now().UTC().Truncate(time.Second)

		shipmentID := uuid.NewString()
		productID := uuid.NewString()
		userID := uuid.NewString()
		defer cleanupBookingFixture(ctx, pg, shipmentID, productID, userID)

		sh := createTestShipment(t, ctx, s, shipmentID)
		createTestProduct(t, ctx, s, productID, sh.ID())
		createTestUser(t, ctx, s, userID, uniqueTelegramID())

		bookingID := uuid.NewString()
		insertBooking(t, ctx, s, bookingID, productID, userID, "pending", now.Add(time.Hour))

		_, err := s.UpdateBooking(ctx, product.BookingID(bookingID),
			func(b *product.Booking) error {
				return product.ErrBookingInvalidStatusTransition
			})

		// Ошибка fn должна вернуться наружу (HTTP 409 по контракту).
		require.ErrorIs(t, err, product.ErrBookingInvalidStatusTransition)

		// UPDATE под транзакцией откатился: статус не изменился.
		require.Equal(t, "pending", bookingStatus(t, ctx, s, bookingID),
			"ошибка fn должна откатывать изменение статуса")
	})

	t.Run("non-existent booking returns ErrBookingNotFound", func(t *testing.T) {
		ctx := context.Background()
		pg := MustPgPool()

		if pg == nil {
			t.Skip("TEST_DATABASE_URL is not set")
		}
		defer pg.Close()

		s := &Shop{pg: pg}

		require.NotPanics(t, func() {
			_, err := s.UpdateBooking(ctx,
				product.BookingID("00000000-0000-0000-0000-000000000000"),
				func(b *product.Booking) error { return nil })

			// Доменная ошибка → writeError отдаёт HTTP 404.
			require.ErrorIs(t, err, product.ErrBookingNotFound)
		})
	})
}
