package product

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/shipment"
)

type ProductID string

type ProductStatus string

const (
	ProductAvailable ProductStatus = "available" // доступен для продажи
	ProductSold      ProductStatus = "sold"      // продан
	ProductBooked    ProductStatus = "booked"    // забронирован
)

type Product struct {
	id           ProductID
	name         string
	priceKopecks int64
	production   string
	description  string
	isSold       bool
	shipmentID   shipment.ID
	photos       []string
}

func New(id ProductID,
	name string,
	priceKopecks int64,
	production string,
	description string,
	shipmentID shipment.ID) (*Product, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("invalid name: %w", ErrProductInvalid)
	}
	if priceKopecks < 1 {
		return nil, fmt.Errorf("invalid price: %w", ErrProductInvalid)
	}
	if id == "" {
		return nil, fmt.Errorf("invalid product id: %w", ErrProductInvalid)
	}
	if shipmentID == "" {
		return nil, fmt.Errorf("invalid shipment id: %w", ErrProductInvalid)
	}
	return &Product{
		id:           id,
		name:         name,
		priceKopecks: priceKopecks,
		production:   production,
		description:  description,
		isSold:       false,
		shipmentID:   shipmentID,
		photos:       []string{},
	}, nil
}

func RestoreProduct(id ProductID,
	name string,
	price int64,
	production string,
	description string,
	isSold bool,
	shipmentID shipment.ID,
	photos []string) *Product {
	copyPhotos := slices.Clone(photos)
	if copyPhotos == nil {
		copyPhotos = []string{}
	}
	return &Product{
		id:           id,
		name:         name,
		priceKopecks: price,
		production:   production,
		description:  description,
		isSold:       isSold,
		shipmentID:   shipmentID,
		photos:       copyPhotos,
	}
}

func (p *Product) ID() ProductID {
	return p.id
}

func (p *Product) PriceKopecks() int64 {
	return p.priceKopecks
}

func (p *Product) Name() string {
	return p.name
}

func (p *Product) Production() string {
	return p.production
}

func (p *Product) Description() string {
	return p.description
}

func (p *Product) IsSold() bool {
	return p.isSold
}
func (p *Product) ShipmentID() shipment.ID {
	return p.shipmentID
}

func (p *Product) Photos() []string {
	copyPhotos := slices.Clone(p.photos)
	if copyPhotos == nil {
		copyPhotos = []string{}
	}
	return copyPhotos
}

func (p *Product) Sell() error {
	if !p.isSold {
		p.isSold = true
		return nil
	}
	return ErrProductAlreadySold
}

func (p *Product) UnSell() error {
	if p.isSold {
		p.isSold = false
		return nil
	}
	return ErrProductNotSold
}

func (p *Product) Status(hasActiveBooking bool) ProductStatus {
	if p.isSold {
		return ProductSold
	}
	if hasActiveBooking {
		return ProductBooked
	}
	return ProductAvailable
}

func (p *Product) CanBeBooked(hasActiveBooking bool) error {
	if p.isSold {
		return ErrProductAlreadySold
	}
	if hasActiveBooking {
		return ErrProductAlreadyBooked
	}
	return nil
}

func GenUUID() ProductID {
	return ProductID(uuid.New().String())
}
