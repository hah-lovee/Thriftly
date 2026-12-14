package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Shop) CreateBookingIfFree(ctx context.Context, b *product.Booking, now time.Time) error {

	// Начинаем транзакцию
	tx, err := s.pg.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		productID   string
		name        string
		price       int64
		production  string
		description string
		isSold      bool
		shipmentID  string
		photos      []string
	)

	// Проверяем, что продукт существует и блокируем его запись для обновления
	err = tx.QueryRow(ctx,
		`SELECT id, name, price_kopecks, production, description, is_sold, shipment_id, photos
		FROM products WHERE id = $1 FOR UPDATE`, b.ProductID()).Scan(&productID, &name, &price, &production, &description, &isSold, &shipmentID, &photos)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return product.ErrProductNotFound
		}
		return fmt.Errorf("select product for update: %w", err)
	}

	// закрываем просроченные бронирования для продукта
	_, err = tx.Exec(ctx, `
		update bookings set status = 'expired'
		where product_id = $1 
			and status in ('pending', 'confirmed') 
			and deadline < $2`,
		b.ProductID(), now)
	if err != nil {
		return fmt.Errorf("update bookings: %w", err)
	}

	// Проверяем, есть ли активные бронирования для продукта
	var activeBookingExists bool
	err = tx.QueryRow(ctx, `
	SELECT EXISTS (
  		SELECT 1 FROM bookings
  		WHERE 
			product_id = $1 AND status IN ('pending', 'confirmed') 
			AND deadline >= $2);`,
		b.ProductID(), now).Scan(&activeBookingExists)
	if err != nil {
		return fmt.Errorf("check active bookings: %w", err)
	}

	p := product.RestoreProduct(product.ProductID(productID),
		name, price, production, description, isSold,
		shipment.ID(shipmentID), photos)
	err = p.CanBeBooked(activeBookingExists)
	if err != nil {
		return fmt.Errorf("check if product can be booked: %w", err)
	}

	// Создаем бронирование
	_, err = tx.Exec(ctx, `
	INSERT INTO bookings (id, product_id, user_id, status, deadline)
	VALUES ($1, $2, $3, $4, $5)`, b.ID(), b.ProductID(), b.UserID(), b.Status(), b.Deadline())

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return product.ErrProductAlreadyBooked
		}
		return fmt.Errorf("insert booking: %w", err)
	}
	// Фиксируем транзакцию
	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
