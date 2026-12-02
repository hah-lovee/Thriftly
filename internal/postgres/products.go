package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/shop"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ProductRepository struct {
	ID               product.ProductID `db:"id"`
	Name             string            `db:"name"`
	PriceKopecks     int64             `db:"price_kopecks"`
	Production       string            `db:"production"`
	Description      string            `db:"description"`
	IsSold           bool              `db:"is_sold"`
	ShipmentID       shipment.ID       `db:"shipment_id"`
	Photos           []string          `db:"photos"`
	HasActiveBooking bool              `db:"has_active_booking"`
}

func (s *Shop) CreateProduct(ctx context.Context, p *product.Product) error {
	_, err := s.pg.Exec(ctx, `
		INSERT INTO products (id, name, price_kopecks, 
		production, description, shipment_id, photos)
		VALUES ($1, $2, $3, $4, $5, $6, $7);`,
		string(p.ID()), p.Name(), p.PriceKopecks(), p.Production(),
		p.Description(), string(p.ShipmentID()), p.Photos(),
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation {
			return shipment.ErrShipmentNotFound
		}
		return fmt.Errorf("insert product: %w", err)
	}
	return nil
}

func (s *Shop) GetProduct(ctx context.Context, id product.ProductID, now time.Time) (shop.ProductListItem, error) {
	var (
		productID   string
		name        string
		price       int64
		production  string
		description string
		isSold      bool
		shipmentID  string
		photos      []string
		hasBooking  bool
	)
	err := s.pg.QueryRow(ctx,
		`SELECT
			p.id,
			p.name,
			p.price_kopecks,
			p.production,
			p.description,
			p.is_sold,
			p.shipment_id,
			p.photos,
			EXISTS (
				SELECT 1
				FROM bookings b
				WHERE b.product_id = p.id
				AND b.status IN ('pending', 'confirmed')
				AND b.deadline >= $2
			) AS has_active_booking
		FROM products p
		WHERE p.id = $1;`,
		string(id), now).Scan(&productID, &name, &price, &production, &description, &isSold, &shipmentID, &photos, &hasBooking)

	if errors.Is(err, pgx.ErrNoRows) {
		return shop.ProductListItem{}, product.ErrProductNotFound
	}

	if err != nil {
		return shop.ProductListItem{}, fmt.Errorf("get product: %w", err)
	}

	p := product.RestoreProduct(product.ProductID(productID),
		name, price, production, description, isSold,
		shipment.ID(shipmentID), photos)

	return shop.ProductListItem{
		Product:          p,
		HasActiveBooking: hasBooking,
	}, nil
}

func (s *Shop) ListProducts(ctx context.Context, f shop.ProductFilter, now time.Time) (shop.ProductListResult, error) {
	rows, err := s.pg.Query(ctx, `
		SELECT
			p.id,
			p.name,
			p.price_kopecks,
			p.production,
			p.description,
			p.is_sold,
			p.shipment_id,
			p.photos,
			EXISTS (
				SELECT 1
				FROM bookings b
				WHERE b.product_id = p.id
				AND b.status IN ('pending', 'confirmed')
				AND b.deadline >= $1
			) AS has_active_booking
		FROM products p
		JOIN shipments s ON p.shipment_id = s.id
		ORDER BY s.date DESC, p.id DESC
		LIMIT $2 OFFSET $3;`, now, f.Limit+1 /* hasMore */, f.Offset)

	if err != nil {
		return shop.ProductListResult{}, fmt.Errorf("query products: %w", err)
	}
	defer rows.Close()

	p, err := pgx.CollectRows(rows, pgx.RowToStructByName[ProductRepository])
	if err != nil {
		return shop.ProductListResult{}, fmt.Errorf("collect products: %w", err)
	}
	items := make([]shop.ProductListItem, len(p))
	for i, item := range p {
		items[i] = shop.ProductListItem{
			Product: product.RestoreProduct(product.ProductID(item.ID),
				item.Name, item.PriceKopecks, item.Production, item.Description,
				item.IsSold, shipment.ID(item.ShipmentID), item.Photos),
			HasActiveBooking: item.HasActiveBooking}
	}

	hasMore := len(items) > f.Limit
	if hasMore {
		items = items[:f.Limit]
	}

	return shop.ProductListResult{Items: items, HasMore: hasMore}, nil
}
