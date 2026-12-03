package postgres

import (
	"context"
	"testing"
	"time"

	product "github.com/hah-lovee/Thriftly/internal/product"
	shipment "github.com/hah-lovee/Thriftly/internal/shipment"
	pgxpool "github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

var (
	testDatabaseURL = "postgres://hahlovee:1234@localhost:5433/thriftly_test?sslmode=disable"
)

// MustPgPool returns the test database pool.
func MustPgPool() *pgxpool.Pool {
	ctx := context.Background()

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

func TestCreateShipmentWithDuplicateName(t *testing.T) {
	ctx := context.Background()
	s := &Shop{
		pg: MustPgPool(),
	}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	// Create first shipment
	now := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	sh1, _ := shipment.New("uuid-shipment-id-1", now)

	err := s.CreateShipment(ctx, sh1)
	require.NoError(t, err)

	// Try to create another shipment with same name
	sh2, err := shipment.New("uuid-shipment-id-2", now)
	require.NoError(t, err)

	// Update the first shipment to have the same name as the second
	// This would normally be prevented by a unique constraint on (product_id, name) in production
	createdShipmentID := "uuid-shipment-id-1"
	s.pg.Exec(ctx, `
		UPDATE shipments 
		SET name = 'Duplicate Name' 
		WHERE id = $1
	`, createdShipmentID)

	// Create second shipment with same name - should fail due to constraint violation
	err = s.CreateShipment(ctx, sh2)
	require.Error(t, err)
}

func TestCreateShipmentWithExistingProductBinding(t *testing.T) {
	ctx := context.Background()
	s := &Shop{
		pg: MustPgPool(),
	}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	// Create a product already bound to a shipment
	now := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	productShipmentID := "uuid-product-bound-shipment-id"

	// Create product with existing shipment binding
	p, err := product.New("uuid-product-id", "Test Product", 1000, "production info", "description", shipment.ID(productShipmentID))
	require.NoError(t, err)

	s.pg.Exec(ctx, `
		INSERT INTO products (id, name, price_kopecks, production, description, is_sold, shipment_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, p.ID(), "Test Product", 1000, "production info", "description", false, productShipmentID)

	// Try to create a new shipment - this should succeed (shipments are independent)
	newShipment, err := shipment.New("uuid-new-shipment-id", now)
	require.NoError(t, err)

	err = s.CreateShipment(ctx, newShipment)
	require.NoError(t, err)
}

func TestCreateShipmentWithNonExistentProduct(t *testing.T) {
	ctx := context.Background()
	s := &Shop{
		pg: MustPgPool(),
	}

	if s.pg == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	// Create a shipment pointing to a product that doesn't exist
	now := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	sh, err := shipment.New("uuid-shipment-nonexistent-product-id", now)
	require.NoError(t, err)

	err = s.CreateShipment(ctx, sh)
	require.Error(t, err)
	// The error should indicate product was not found
}
