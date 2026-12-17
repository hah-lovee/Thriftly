package httpapi

import (
	"time"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/shop"
	"github.com/hah-lovee/Thriftly/internal/storage"
)

type ShipmentDTO struct {
	ID   string    `json:"id"`
	Date time.Time `json:"date"`
}

func toShipmentDTO(sh *shipment.Shipment) ShipmentDTO {
	return ShipmentDTO{
		ID:   string(sh.ID()),
		Date: sh.Date(),
	}
}

type ProductDTO struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	PriceKopecks int64    `json:"priceKopecks"`
	Production   string   `json:"production"`
	Description  string   `json:"description"`
	Status       string   `json:"status"`
	Photos       []string `json:"photos"`
	ShipmentID   string   `json:"shipmentId"`
}

func toProductDTO(item shop.ProductListItem, mediaBaseURL string) ProductDTO {
	photos := item.Product.Photos()
	for i, key := range photos {
		photos[i] = mediaBaseURL + "/" + key
	}

	return ProductDTO{
		ID:           string(item.Product.ID()),
		Name:         item.Product.Name(),
		PriceKopecks: item.Product.PriceKopecks(),
		Production:   item.Product.Production(),
		Description:  item.Product.Description(),
		Status:       string(item.Product.Status(item.HasActiveBooking)),
		Photos:       photos,
		ShipmentID:   string(item.Product.ShipmentID()),
	}
}

type ProductListDTO struct {
	Items   []ProductDTO `json:"items"`
	HasMore bool         `json:"hasMore"`
}

func toProductListDTO(list shop.ProductListResult, mediaBaseURL string) ProductListDTO {
	items := make([]ProductDTO, len(list.Items))
	for i, p := range list.Items {
		items[i] = toProductDTO(p, mediaBaseURL)
	}
	return ProductListDTO{
		Items:   items,
		HasMore: list.HasMore,
	}
}

type ImageDTO struct {
	URL string `json:"url"`
}

func toImageDTO(img *storage.Image) ImageDTO {
	return ImageDTO{img.Name}

}

// BookingDTO — базовый DTO брони (контракт 3.2): клиент,
// а также ответ на действия cancel, confirm и reject.
type BookingDTO struct {
	ID        string `json:"id"`
	ProductID string `json:"productId"`
	Status    string `json:"status"`
	Deadline  string `json:"deadline"` // RFC 3339
}

func toBookingDTO(b *product.Booking) BookingDTO {
	return BookingDTO{
		ID:        string(b.ID()),
		ProductID: string(b.ProductID()),
		Status:    string(b.Status()),
		Deadline:  b.Deadline().UTC().Format(time.RFC3339),
	}
}

// BookingUserDTO — пользователь в админском DTO брони (контракт 3.3).
// Username — единственное поле API, где null допустим.
type BookingUserDTO struct {
	ID         string  `json:"id"`
	TelegramID int64   `json:"telegramId"`
	Username   *string `json:"username"` // nil ↔ NULL ↔ JSON null
}

// BookingProductDTO — товар, вложенный в админский DTO брони (контракт 3.3).
type BookingProductDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	PriceKopecks int64  `json:"priceKopecks"`
	Status       string `json:"status"` // Product.Status(hasActiveBooking)
}

// AdminBookingDTO — административный DTO брони (контракт 3.3),
// используется только в списке GET /api/bookings.
type AdminBookingDTO struct {
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Deadline string            `json:"deadline"`
	User     BookingUserDTO    `json:"user"`
	Product  BookingProductDTO `json:"product"`
}

func toAdminBookingDTO(item shop.BookingListItem) AdminBookingDTO {
	return AdminBookingDTO{
		ID:       string(item.Booking.ID()),
		Status:   string(item.Booking.Status()),
		Deadline: item.Booking.Deadline().UTC().Format(time.RFC3339),
		User: BookingUserDTO{
			ID:         string(item.User.ID),
			TelegramID: item.User.TelegramID,
			Username:   item.User.Username,
		},
		Product: BookingProductDTO{
			ID:           string(item.Product.Product.ID()),
			Name:         item.Product.Product.Name(),
			PriceKopecks: item.Product.Product.PriceKopecks(),
			Status:       string(item.Product.Product.Status(item.Product.HasActiveBooking)),
		},
	}
}

// BookingListDTO — конверт списка броней клиента (контракт 4.8).
type BookingListDTO struct {
	Items   []BookingDTO `json:"items"`
	HasMore bool         `json:"hasMore"`
}

// AdminBookingListDTO — конверт списка броней для админа (контракт 4.10).
type AdminBookingListDTO struct {
	Items   []AdminBookingDTO `json:"items"`
	HasMore bool              `json:"hasMore"`
}

func toBookingListDTO(list shop.BookingListResult) BookingListDTO {
	items := make([]BookingDTO, len(list.Items)) // make — items никогда не null
	for i := range list.Items {
		items[i] = toBookingDTO(list.Items[i].Booking)
	}
	return BookingListDTO{Items: items, HasMore: list.HasMore}
}

func toAdminBookingListDTO(list shop.BookingListResult) AdminBookingListDTO {
	items := make([]AdminBookingDTO, len(list.Items)) // make — items никогда не null
	for i := range list.Items {
		items[i] = toAdminBookingDTO(list.Items[i])
	}
	return AdminBookingListDTO{Items: items, HasMore: list.HasMore}
}
