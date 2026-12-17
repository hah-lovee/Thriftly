package httpapi

import (
	"time"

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
	url string `json:"url"`
}

func toImageDTO(img *storage.Image) ImageDTO {
	return ImageDTO{img.Name}
}
