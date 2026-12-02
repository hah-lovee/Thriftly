package postgres

import (
	"context"
	"fmt"

	"github.com/hah-lovee/Thriftly/internal/shipment"
)

func (s *Shop) CreateShipment(ctx context.Context, sh *shipment.Shipment) error {
	_, err := s.pg.Exec(ctx, `
		INSERT INTO shipments (id, date)
		VALUES ($1, $2);`,
		string(sh.ID()), sh.Date(),
	)
	if err != nil {
		return fmt.Errorf("insert shipment: %w", err)
	}
	return err
}
