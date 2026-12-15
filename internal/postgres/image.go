package postgres

import (
	"context"
	"fmt"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/jackc/pgx/v5"
)

func (s *Shop) AddImageToProduct(ctx context.Context, id product.ProductID, name string) error {
	_, err := s.pg.Exec(ctx, `
	UPDATE products
	SET photos = array_append(photos, $2)
	WHERE id = $1 AND NOT ($2 = ANY(photos));`, id, name)
	if err == pgx.ErrNoRows {
		return product.ErrProductNotFound
	}
	if err != nil {
		return fmt.Errorf("update product photo: %w", err)
	}
	return nil
}
