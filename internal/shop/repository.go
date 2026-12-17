package shop

import (
	"context"
	"time"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/user"
)

type Repository interface {
	CreateShipment(ctx context.Context, s *shipment.Shipment) error
	CreateProduct(ctx context.Context, p *product.Product) error
	ListProducts(ctx context.Context, f ProductFilter, now time.Time) (ProductListResult, error)

	GetProduct(ctx context.Context, id product.ProductID, now time.Time) (ProductListItem, error)
	CreateBookingIfFree(ctx context.Context, b *product.Booking, now time.Time) error
	UpdateBooking(ctx context.Context, id product.BookingID, fn func(*product.Booking) error) (*product.Booking, error)

	// AddFavorite(ctx context.Context, userID user.ID, productID product.ProductID) error
	// DeleteFavorite(ctx context.Context, userID user.ID, productID product.ProductID) error
	// ListFavorites(ctx context.Context, userID user.ID, now time.Time) ([]ProductListItem, error)

	ListBookings(ctx context.Context, f BookingFilter, now time.Time) (BookingListResult, error)
	// SellWithBooking(ctx context.Context, productID product.ProductID, bookingID product.BookingID, now time.Time) error
	// SellWithoutBooking(ctx context.Context, productID product.ProductID, now time.Time) error

	// ExpireBookings(ctx context.Context, now time.Time) ([]*product.Booking, error)
	// UpdateProduct(ctx context.Context, id product.ProductID, fn func(*product.Product) error) (*product.Product, error)
	AddImageToProduct(ctx context.Context, id product.ProductID, name string) error
}

type ProductFilter struct {
	Limit  int // сколько товаров хотим получить
	Offset int // сколько товаров пропустить
}

type BookingFilter struct {
	Limit, Offset      int
	UserID             *user.ID               // nil = без фильтра (админский список)
	Status             *product.BookingStatus // nil = без фильтра (админский список)
	DeadlineDescending bool                   // false для /api/bookings (asc), true для /api/bookings/my (desc)
}
type BookingUser struct {
	ID         user.ID
	TelegramID int64
	Username   *string // nil ↔ NULL ↔ JSON null (контракт 3.3)
}
type BookingListItem struct {
	Booking *product.Booking
	User    BookingUser
	Product ProductListItem // даёт Product.Status(hasActiveBooking) для админского DTO
}
type BookingListResult struct {
	Items   []BookingListItem
	HasMore bool
}

type ProductListItem struct {
	Product          *product.Product
	HasActiveBooking bool
}

type ProductListResult struct {
	Items   []ProductListItem
	HasMore bool
}
