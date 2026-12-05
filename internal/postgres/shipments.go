package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Shop) CreateShipment(ctx context.Context, sh *shipment.Shipment) error {
	_, err := s.pg.Exec(ctx, `
		INSERT INTO shipments (id, date)
		VALUES ($1, $2);`,
		string(sh.ID()), sh.Date(),
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return ErrShipmentAlreadyExists
		}

		return fmt.Errorf("insert shipment: %w", err)
	}
	return nil
}
