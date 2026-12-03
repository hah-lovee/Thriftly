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
				_, err := s.pg.Exec(ctx, `
					INSERT INTO bookings (id, product_id, user_id, status, deadline)
					VALUES ($1, $2, $3, 'confirmed', $4)
				`,
					tt.bookingID,
					pp.ID(),
					"550e8400-e29b-41d4-a716-446655440016",
					time.Now().Add(time.Hour),
				)
				require.NoError(t, err)
			}

			defer func() {
				if tt.bookingID != "" {
					_, _ = s.pg.Exec(ctx, `DELETE FROM bookings WHERE id = $1`, tt.bookingID)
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
	err = s.CreateProduct(ctx, pp)
	require.Error(t, err)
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

	_, err := s.pg.Exec(ctx, `
		INSERT INTO bookings (id, product_id, user_id, status, deadline)
		VALUES ($1, $2, $3, 'confirmed', $4)
	`,
		bookingID,
		pp.ID(),
		"550e8400-e29b-41d4-a716-446655440044",
		now.Add(-time.Hour),
	)
	require.NoError(t, err)

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM bookings WHERE id = $1`, bookingID)
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = $1`, pp.ID())
		_, _ = s.pg.Exec(ctx, `DELETE FROM shipments WHERE id = $1`, sh.ID())
	}()

	got, err := s.GetProduct(ctx, pp.ID(), now)
	require.NoError(t, err)
	require.NotNil(t, got.Product)
	require.False(t, got.HasActiveBooking)
}

func TestListProductsJoinShipmentNotFound(t *testing.T) {
	ctx := context.Background()
	s := &Shop{pg: MustPgPool()}

	if s.pg == nil {
		t.Skip("test database is not available")
		return
	}
	defer s.pg.Close()

	now := time.Now().UTC()

	productIDs := []string{
		"550e8400-e29b-41d4-a716-446655440051",
		"550e8400-e29b-41d4-a716-446655440052",
		"550e8400-e29b-41d4-a716-446655440053",
	}

	shipmentIDs := []string{
		"550e8400-e29b-41d4-a716-446655440054",
		"550e8400-e29b-41d4-a716-446655440055",
		"550e8400-e29b-41d4-a716-446655440056",
	}

	for i := range productIDs {
		pp, err := product.New(
			product.ProductID(productIDs[i]),
			fmt.Sprintf("Test Product %d", i),
			1000,
			"production info",
			"description",
			shipment.ID(shipmentIDs[i]),
		)
		require.NoError(t, err)

		_, err = s.pg.Exec(ctx, `
			INSERT INTO products
				(id, name, price_kopecks, production, description, is_sold, shipment_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`,
			pp.ID(),
			pp.Name(),
			1000,
			pp.Production(),
			"description",
			false,
			pp.ShipmentID(),
		)
		require.NoError(t, err)
	}

	defer func() {
		_, _ = s.pg.Exec(ctx, `DELETE FROM products WHERE id = ANY($1)`, productIDs)
	}()

	result, err := s.ListProducts(ctx, shop.ProductFilter{
		Limit:  100,
		Offset: 0,
	}, now)

	require.NoError(t, err)

	// Товары с отсутствующими отправлениями не должны попадать в результат JOIN.
	for _, item := range result.Items {
		require.NotContains(t, productIDs, string(item.Product.ID()))
	}
}
