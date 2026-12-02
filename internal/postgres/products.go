package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/jackc/pgx/v5/pgconn"
)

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
