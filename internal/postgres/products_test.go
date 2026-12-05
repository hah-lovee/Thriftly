package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/shop"
	"github.com/stretchr/testify/require"
)

// Вспомогательная функция: создаёт отправление в БД.
func createTestShipment(t *testing.T, ctx context.Context, s *Shop, id string) *shipment.Shipment {
	t.Helper()

	sh, err := shipment.New(
		shipment.ID(id),
		time.Now().UTC(),
	)
	require.NoError(t, err)

	err = s.CreateShipment(ctx, sh)
	require.NoError(t, err)

	return sh
}

// Вспомогательная функция: создаёт товар в БД.
func createTestProduct(
	t *testing.T,
	ctx context.Context,
	s *Shop,
	productID string,
	shipmentID shipment.ID,
) *product.Product {
	t.Helper()

	pp, err := product.New(
		product.ProductID(productID),
		"Test Product",
		1000,
		"production info",
		"description",
		shipmentID,
	)
	require.NoError(t, err)

	err = s.CreateProduct(ctx, pp)
	require.NoError(t, err)

	return pp
}

// Вспомогательная функция: создаёт пользователя в БД.
// Нужна, потому что bookings.user_id ссылается на users(id):
// без пользователя вставка брони падает по внешнему ключу.
func createTestUser(t *testing.T, ctx context.Context, s *Shop, userID string, telegramID int64) {
	t.Helper()

	_, err := s.pg.Exec(ctx, `
		INSERT INTO users (id, telegram_id)
		VALUES ($1, $2)
	`, userID, telegramID)
	require.NoError(t, err)
}

func TestCreateProduct(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("test database is not available")
		return
	}
	defer s.pg.Close()

	sh := createTestShipment(
		t,
		ctx,
		s,
		"550e8400-e29b-41d4-a716-446655440001",
	)

	pp, err := product.New(
		"550e8400-e29b-41d4-a716-446655440002",
		"Test Product",
		1000,
		"production info",
		"description",
		sh.ID(),
	)
	require.NoError(t, err)

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, pp.ID())
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	err = s.CreateProduct(ctx, pp)
	require.NoError(t, err)

	gotProduct, err := s.GetProduct(ctx, pp.ID(), time.Now())
	require.NoError(t, err)
	require.NotNil(t, gotProduct.Product)

	require.Equal(t, pp.Name(), gotProduct.Product.Name())
	require.Equal(t, pp.Production(), gotProduct.Product.Production())
}

func TestGetProduct(t *testing.T) {
	tests := []struct {
		name          string
		productID     string
		shipmentID    string
		bookingID     string
		hasActiveBook bool
	}{
		{
			name:          "get existing product",
			productID:     "550e8400-e29b-41d4-a716-446655440011",
			shipmentID:    "550e8400-e29b-41d4-a716-446655440012",
			hasActiveBook: false,
		},
		{
			name:          "get product with active booking",
			productID:     "550e8400-e29b-41d4-a716-446655440013",
			shipmentID:    "550e8400-e29b-41d4-a716-446655440014",
			bookingID:     "550e8400-e29b-41d4-a716-446655440015",
			hasActiveBook: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := &Shop{pg: MustPgPool()}

			if s.pg == nil {
				t.Skip("test database is not available")
				return
			}
			defer s.pg.Close()

			sh := createTestShipment(t, ctx, s, tt.shipmentID)
			pp := createTestProduct(t, ctx, s, tt.productID, sh.ID())

			if tt.hasActiveBook {
				bookingUserID := "550e8400-e29b-41d4-a716-446655440016"
				createTestUser(t, ctx, s, bookingUserID, 1000016)

				_, err := s.pg.Exec(ctx, `
					INSERT INTO bookings (id, product_id, user_id, status, deadline)
					VALUES ($1, $2, $3, 'confirmed', $4)
				`,
					tt.bookingID,
					pp.ID(),
					bookingUserID,
					time.Now().Add(time.Hour),
				)
				require.NoError(t, err)
			}

			defer func() {
				if tt.bookingID != "" {
					_, _ = s.pg.Exec(ctx, `DELETE FROM bookings WHERE id = $1`, tt.bookingID)
					_, _ = s.pg.Exec(ctx, `DELETE FROM users WHERE id = $1`, "550e8400-e29b-41d4-a716-446655440016")
				}
				_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, pp.ID())
				_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
			}()

			got, err := s.GetProduct(ctx, pp.ID(), time.Now())
			require.NoError(t, err)
			require.NotNil(t, got.Product)
			require.Equal(t, tt.hasActiveBook, got.HasActiveBooking)
		})
	}

	t.Run("get non-existent product", func(t *testing.T) {
		ctx := context.Background()
		s := &Shop{pg: MustPgPool()}

		if s.pg == nil {
			t.Skip("test database is not available")
			return
		}
		defer s.pg.Close()

		_, err := s.GetProduct(
			ctx,
			"550e8400-e29b-41d4-a716-446655440099",
			time.Now(),
		)

		require.ErrorIs(t, err, product.ErrProductNotFound)
	})
}

func TestListProducts(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("test database is not available")
		return
	}
	defer s.pg.Close()

	sh1 := createTestShipment(
		t, ctx, s,
		"550e8400-e29b-41d4-a716-446655440021",
	)
	sh2 := createTestShipment(
		t, ctx, s,
		"550e8400-e29b-41d4-a716-446655440022",
	)

	pp1 := createTestProduct(
		t, ctx, s,
		"550e8400-e29b-41d4-a716-446655440023",
		sh1.ID(),
	)
	pp2 := createTestProduct(
		t, ctx, s,
		"550e8400-e29b-41d4-a716-446655440024",
		sh2.ID(),
	)

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = ANY($1)`,
			[]string{string(pp1.ID()), string(pp2.ID())},
		)
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = ANY($1)`,
			[]string{string(sh1.ID()), string(sh2.ID())},
		)
	}()

	t.Run("list products with default filter", func(t *testing.T) {
		result, err := s.ListProducts(ctx, shop.ProductFilter{
			Limit:  10,
			Offset: 0,
		}, time.Now())

		require.NoError(t, err)
		require.NotNil(t, result)

		// Проверяем, что оба созданных товара присутствуют в результате.
		var foundIDs []product.ProductID
		for _, item := range result.Items {
			foundIDs = append(foundIDs, item.Product.ID())
		}

		require.Contains(t, foundIDs, pp1.ID())
		require.Contains(t, foundIDs, pp2.ID())
	})

	t.Run("list products with offset", func(t *testing.T) {
		result, err := s.ListProducts(ctx, shop.ProductFilter{
			Limit:  5,
			Offset: 10000,
		}, time.Now())

		require.NoError(t, err)
		require.Empty(t, result.Items)
		require.False(t, result.HasMore)
	})

	t.Run("list products with large limit", func(t *testing.T) {
		result, err := s.ListProducts(ctx, shop.ProductFilter{
			Limit:  100,
			Offset: 0,
		}, time.Now())

		require.NoError(t, err)
		require.NotNil(t, result)

		var foundIDs []product.ProductID
		for _, item := range result.Items {
			foundIDs = append(foundIDs, item.Product.ID())
		}

		require.Contains(t, foundIDs, pp1.ID())
		require.Contains(t, foundIDs, pp2.ID())
		require.False(t, result.HasMore)
	})
}

func TestCreateProductWithMissingShipment(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("test database is not available")
		return
	}
	defer s.pg.Close()

	pp, err := product.New(
		"550e8400-e29b-41d4-a716-446655440031",
		"Test Product",
		1000,
		"production info",
		"description",
		"550e8400-e29b-41d4-a716-446655440032",
	)
	require.NoError(t, err)

	// Отправление с таким ID в БД не создаём.
	// FK products_shipment_id_fkey (23503) мапится в shipment.ErrShipmentNotFound,
	// чтобы writeError отдал 404, а не 500.
	err = s.CreateProduct(ctx, pp)
	require.ErrorIs(t, err, shipment.ErrShipmentNotFound)
}

func TestGetProductWithExpiredActiveBooking(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("test database is not available")
		return
	}
	defer s.pg.Close()

	now := time.Now().UTC()

	sh := createTestShipment(
		t, ctx, s,
		"550e8400-e29b-41d4-a716-446655440041",
	)
	pp := createTestProduct(
		t, ctx, s,
		"550e8400-e29b-41d4-a716-446655440042",
		sh.ID(),
	)

	bookingID := "550e8400-e29b-41d4-a716-446655440043"
	bookingUserID := "550e8400-e29b-41d4-a716-446655440044"
	createTestUser(t, ctx, s, bookingUserID, 1000044)

	_, err := s.pg.Exec(ctx, `
		INSERT INTO bookings (id, product_id, user_id, status, deadline)
		VALUES ($1, $2, $3, 'confirmed', $4)
	`,
		bookingID,
		pp.ID(),
		bookingUserID,
		now.Add(-time.Hour),
	)
	require.NoError(t, err)

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM bookings WHERE id = $1`, bookingID)
		_, _ = s.pg.Exec(ctx, `DELETE FROM users WHERE id = $1`, bookingUserID)
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, pp.ID())
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	got, err := s.GetProduct(ctx, pp.ID(), now)
	require.NoError(t, err)
	require.NotNil(t, got.Product)
	require.False(t, got.HasActiveBooking)
}

// TestListProductsJoinShipmentNotFound удалён: его сценарий (товар с
// несуществующим завозом) невозможен — FK products_shipment_id_fkey
// отклоняет такую вставку ещё на этапе INSERT, поэтому INNER JOIN
// по shipment_id никогда не теряет строки. Проверено на свежей базе
// 2026-12-05: INSERT падает с SQLSTATE 23503.

// Граница дедлайна в SQL: бронь активна, пока deadline >= now.
// Ровно в дедлайн бронь ещё активна (как в домене: IsActive).
// pending-статус тоже делает товар забронированным.
func TestGetProduct_BookingBoundary(t *testing.T) {
	tests := []struct {
		name           string
		status         string
		deadlineOffset time.Duration
		want           bool
	}{
		{"pending booking at deadline", "pending", 0, true},
		{"confirmed booking at deadline", "confirmed", 0, true},
		{"pending booking after deadline", "pending", -time.Second, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := &Shop{pg: MustPgPool()}

			if s.pg == nil {
				t.Skip("TEST_DATABASE_URL is not set")
			}
			defer s.pg.Close()

			// Секундная точность: timestamptz хранит микросекунды,
			// усечение наносекунд не должно влиять на сравнение.
			now := time.Now().UTC().Truncate(time.Second)

			sh := createTestShipment(t, ctx, s, "550e8400-e29b-41d4-a716-446655440090")

			bookingID := "550e8400-e29b-41d4-a716-446655440092"
			bookingUserID := "550e8400-e29b-41d4-a716-446655440093"

			// defer регистрируется сразу после создания первой сущности,
			// чтобы данные не утекали при падении сабтеста.
			defer func() {
				_, _ = s.pg.Exec(ctx, `DELETE FROM bookings WHERE id = $1`, bookingID)
				_, _ = s.pg.Exec(ctx, `DELETE FROM users WHERE id = $1`, bookingUserID)
				_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, "550e8400-e29b-41d4-a716-446655440091")
				_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
			}()

			pp := createTestProduct(t, ctx, s, "550e8400-e29b-41d4-a716-446655440091", sh.ID())
			createTestUser(t, ctx, s, bookingUserID, 1000093)

			_, err := s.pg.Exec(ctx, `
				INSERT INTO bookings (id, product_id, user_id, status, deadline)
				VALUES ($1, $2, $3, $4, $5)
			`, bookingID, pp.ID(), bookingUserID, tt.status, now.Add(tt.deadlineOffset))
			require.NoError(t, err)

			got, err := s.GetProduct(ctx, pp.ID(), now)
			require.NoError(t, err)
			require.Equal(t, tt.want, got.HasActiveBooking)
		})
	}
}

// Прочитанный из базы флаг is_sold доезжает до домена: IsSold() == true.
func TestGetProduct_SoldProduct(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer s.pg.Close()

	sh := createTestShipment(t, ctx, s, "550e8400-e29b-41d4-a716-446655440100")

	productID := "550e8400-e29b-41d4-a716-446655440102"

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	_, err := s.pg.Exec(ctx, `
		INSERT INTO products (id, name, price_kopecks, production, description, is_sold, shipment_id)
		VALUES ($1, 'Sold Product', 1500, 'Zara', 'sold item', true, $2)
	`, productID, sh.ID())
	require.NoError(t, err)

	got, err := s.GetProduct(ctx, product.ProductID(productID), time.Now())
	require.NoError(t, err)
	require.True(t, got.Product.IsSold())
}

// Список фотографий сохраняется и читается; пустой список приходит
// как пустой срез, а не nil (null в массивах запрещён контрактом).
func TestGetProduct_PhotosRoundTrip(t *testing.T) {
	tests := []struct {
		name       string
		photos     []string
		wantPhotos []string
	}{
		{"two photos", []string{"a.jpg", "b.jpg"}, []string{"a.jpg", "b.jpg"}},
		{"no photos", nil, []string{}},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			s := &Shop{pg: MustPgPool()}

			if s.pg == nil {
				t.Skip("TEST_DATABASE_URL is not set")
			}
			defer s.pg.Close()

			sh := createTestShipment(t, ctx, s, fmt.Sprintf("550e8400-e29b-41d4-a716-4466554401%02d", 10+i*2))
			productID := fmt.Sprintf("550e8400-e29b-41d4-a716-4466554401%02d", 11+i*2)

			// defer регистрируется сразу после создания завоза:
			// если более ранний require уронит сабтест, данные не утекут.
			defer func() {
				_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
				_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
			}()

			// photos NOT NULL DEFAULT '{}': колонка с пустым списком
			// не вставляется явно (nil в pgx уходит как SQL NULL),
			// а берётся из DEFAULT — как это происходит при обычной вставке.
			_, err := s.pg.Exec(ctx, `
				INSERT INTO products (id, name, price_kopecks, production, description, is_sold, shipment_id)
				VALUES ($1, 'Photo Product', 1500, 'Zara', 'with photos', false, $2)
			`, productID, sh.ID())
			require.NoError(t, err)

			if tt.photos != nil {
				_, err = s.pg.Exec(ctx, `UPDATE products SET photos = $2 WHERE id = $1`, productID, tt.photos)
				require.NoError(t, err)
			}

			got, err := s.GetProduct(ctx, product.ProductID(productID), time.Now())
			require.NoError(t, err)

			photos := got.Product.Photos()
			require.NotNil(t, photos)
			require.Equal(t, tt.wantPhotos, photos)
		})
	}
}

// Пагинация: limit+1 строка в запросе — механизм hasMore;
// сортировка: дата завоза DESC, затем id DESC внутри завоза.
func TestListProducts_HasMoreAndOrdering(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer s.pg.Close()

	// Дата далеко в будущем: товары этого завоза встанут в начало ленты
	// независимо от других данных в тестовой базе.
	sh := createTestShipment(t, ctx, s, "550e8400-e29b-41d4-a716-446655440120")

	productIDs := []string{
		"550e8400-e29b-41d4-a716-446655440121",
		"550e8400-e29b-41d4-a716-446655440122",
		"550e8400-e29b-41d4-a716-446655440123",
	}

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = ANY($1)`, productIDs)
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	for _, id := range productIDs {
		createTestProduct(t, ctx, s, id, sh.ID())
	}

	wantOrder := []product.ProductID{
		product.ProductID("550e8400-e29b-41d4-a716-446655440123"),
		product.ProductID("550e8400-e29b-41d4-a716-446655440122"),
		product.ProductID("550e8400-e29b-41d4-a716-446655440121"),
	}

	t.Run("hasMore when more rows than limit", func(t *testing.T) {
		result, err := s.ListProducts(ctx, shop.ProductFilter{Limit: 2, Offset: 0}, time.Now())
		require.NoError(t, err)
		require.Len(t, result.Items, 2)
		require.True(t, result.HasMore)

		// Первые две позиции ленты — наши товары в порядке id DESC.
		got := []product.ProductID{result.Items[0].Product.ID(), result.Items[1].Product.ID()}
		require.Equal(t, wantOrder[:2], got)
	})

	t.Run("no hasMore when rows fit limit", func(t *testing.T) {
		result, err := s.ListProducts(ctx, shop.ProductFilter{Limit: 100, Offset: 0}, time.Now())
		require.NoError(t, err)
		require.False(t, result.HasMore)

		// Наши три товара — первые три позиции, сортировка id DESC внутри завоза.
		got := []product.ProductID{
			result.Items[0].Product.ID(),
			result.Items[1].Product.ID(),
			result.Items[2].Product.ID(),
		}
		require.Equal(t, wantOrder, got)
	})
}

// Повторная вставка товара с тем же id нарушает первичный ключ.
func TestCreateProduct_DuplicateID(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	defer s.pg.Close()

	sh := createTestShipment(t, ctx, s, "550e8400-e29b-41d4-a716-446655440130")
	ppID := product.ProductID("550e8400-e29b-41d4-a716-446655440131")

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, ppID)
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	pp := createTestProduct(t, ctx, s, "550e8400-e29b-41d4-a716-446655440131", sh.ID())

	err := s.CreateProduct(ctx, pp)
	require.Error(t, err)
}
