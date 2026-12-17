package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/shop"
	"github.com/hah-lovee/Thriftly/internal/user"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type rawBookingListItem struct {
	BookingID        string
	Status           string
	Deadline         time.Time
	UserID           string
	TelegramID       int64
	Username         *string
	ProductID        string
	Name             string
	PriceKopecks     int64
	Production       string
	Description      string
	IsSold           bool
	ShipmentID       string
	Photos           []string
	HasActiveBooking bool
}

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

func (s *Shop) UpdateBooking(ctx context.Context, id product.BookingID, fn func(*product.Booking) error) (*product.Booking, error) {
	// начинаем транзакцию
	tx, err := s.pg.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		productID string
		userID    string
		status    string
		deadline  time.Time
	)

	// получаем данные о бронировании
	err = tx.QueryRow(ctx, `
	select product_id, user_id, status, deadline 
	from bookings where id = $1 for update`, id).Scan(&productID, &userID, &status, &deadline)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("select booking: %w", product.ErrBookingNotFound)
		}
		return nil, fmt.Errorf("select booking: %w", err)
	}

	b := product.RestoreBooking(id, product.ProductID(productID), user.ID(userID), product.BookingStatus(status), deadline)

	// меняем статус
	if err = fn(b); err != nil {
		return nil, fmt.Errorf("update booking fn: %w", err)
	}
	// обновляем в бд
	_, err = tx.Exec(ctx, `
		update bookings 
		SET status = $1 where id = $2`, b.Status(), id)
	if err != nil {
		return nil, fmt.Errorf("update booking status: %w", err)
	}
	// завершаем транзакцию
	err = tx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}

	return b, nil
}

func (s *Shop) ListBookings(ctx context.Context, f shop.BookingFilter, now time.Time) (shop.BookingListResult, error) {
	// 1. Определить направление сортировки из фильтра
	orderDir := "ASC"
	if f.DeadlineDescending {
		orderDir = "DESC"
	}
	// 2. сам запрос
	rows, err := s.pg.Query(ctx, `
		select
			b.id, b.status, b.deadline,
			u.id, u.telegram_id, u.username,
			p.id, p.name, p.price_kopecks, p.production,
			p.description, p.is_sold, p.shipment_id, p.photos,
			EXISTS (
				select 1 from bookings ab
				where ab.product_id = p.id
					and ab.status in ('pending', 'confirmed')
					and ab.deadline >= $3
			) as has_active_booking
			from bookings b
			join users u on b.user_id = u.id
			join products p on b.product_id = p.id
			
			where ($1::uuid is null or b.user_id = $1)
				and ($2::text is null or b.status = $2)
			order by b.deadline `+orderDir+`, b.id DESC
			limit $4 offset $5`,
		f.UserID,
		f.Status,
		now,
		f.Limit+1,
		f.Offset,
	)

	if err != nil {
		return shop.BookingListResult{}, fmt.Errorf("list booking: %w", err)
	}
	defer rows.Close()

	// 3. сканировать строки в промежуточный тип
	var items []shop.BookingListItem
	for rows.Next() {
		var raw rawBookingListItem
		err := rows.Scan(&raw.BookingID, &raw.Status, &raw.Deadline,
			&raw.UserID, &raw.TelegramID, &raw.Username,
			&raw.ProductID, &raw.Name, &raw.PriceKopecks,
			&raw.Production, &raw.Description, &raw.IsSold,
			&raw.ShipmentID, &raw.Photos,
			&raw.HasActiveBooking)
		if err != nil {
			return shop.BookingListResult{}, fmt.Errorf("scan booking row: %w", err)
		}

		b := product.RestoreBooking(product.BookingID(raw.BookingID),
			product.ProductID(raw.ProductID),
			user.ID(raw.UserID),
			product.BookingStatus(raw.Status),
			raw.Deadline,
		)
		items = append(items, shop.BookingListItem{
			Booking: b,
			User: shop.BookingUser{
				ID:         user.ID(raw.UserID),
				TelegramID: raw.TelegramID,
				Username:   raw.Username,
			},
			Product: shop.ProductListItem{
				Product: product.RestoreProduct(
					product.ProductID(raw.ProductID),
					raw.Name, raw.PriceKopecks, raw.Production,
					raw.Description, raw.IsSold,
					shipment.ID(raw.ShipmentID), raw.Photos,
				),
				HasActiveBooking: raw.HasActiveBooking,
			},
		})
	}
	// 4. Определить hasMore
	hasMore := len(items) > f.Limit
	if hasMore {
		items = items[:f.Limit]
	}

	// 5. Никогда не возвращать nil-срез
	if items == nil {
		items = []shop.BookingListItem{}
	}

	return shop.BookingListResult{Items: items, HasMore: hasMore}, nil
}
