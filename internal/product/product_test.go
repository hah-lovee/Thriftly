package product

import (
	"errors"
	"testing"

	"github.com/hah-lovee/Thriftly/internal/shipment"
)

// Status: итоговый статус для ответа клиенту.
// Все четыре комбинации двух входных фактов.
func TestProduct_Status(t *testing.T) {
	tests := []struct {
		name             string
		isSold           bool
		hasActiveBooking bool
		want             ProductStatus
	}{
		{"not sold, no active booking", false, false, ProductAvailable},
		{"not sold, active booking", false, true, ProductBooked},
		{"sold, no active booking", true, false, ProductSold},
		// Продан важнее брони: бронь на проданном товаре ничего не меняет.
		{"sold, active booking", true, true, ProductSold},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Product{isSold: tt.isSold}

			got := p.Status(tt.hasActiveBooking)

			if got != tt.want {
				t.Errorf("Status(%v) with isSold=%v: got %q, want %q", tt.hasActiveBooking, tt.isSold, got, tt.want)
			}
		})
	}
}

// CanBeBooked: бронировать нельзя проданный товар и товар с активной бронью.
func TestProduct_CanBeBooked(t *testing.T) {
	tests := []struct {
		name             string
		isSold           bool
		hasActiveBooking bool
		wantErr          error
	}{
		{"not sold, no active booking", false, false, nil},
		{"not sold, active booking", false, true, ErrProductAlreadyBooked},
		{"sold, no active booking", true, false, ErrProductAlreadySold},
		// И продан, и есть бронь: выигрывает «продан» (проверяется первым).
		{"sold, active booking", true, true, ErrProductAlreadySold},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Product{isSold: tt.isSold}

			err := p.CanBeBooked(tt.hasActiveBooking)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("CanBeBooked(%v) with isSold=%v: err = %v, want %v",
					tt.hasActiveBooking, tt.isSold, err, tt.wantErr)
			}
		})
	}
}

func TestProduct_Sell(t *testing.T) {
	tests := []struct {
		name       string
		isSold     bool
		wantErr    error
		wantIsSold bool // состояние ПОСЛЕ вызова
	}{
		{"not sold can be sold", false, nil, true},
		{"sold cannot be sold again", true, ErrProductAlreadySold, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Product{isSold: tt.isSold}

			err := p.Sell()

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Sell() with isSold=%v: err = %v, want %v", tt.isSold, err, tt.wantErr)
			}
			if p.isSold != tt.wantIsSold {
				t.Errorf("Sell() with isSold=%v: isSold after = %v, want %v", tt.isSold, p.isSold, tt.wantIsSold)
			}
		})
	}
}

func TestProduct_UnSell(t *testing.T) {
	tests := []struct {
		name       string
		isSold     bool
		wantErr    error
		wantIsSold bool
	}{
		{"sold can be unsold", true, nil, false},
		{"not sold cannot be unsold", false, ErrProductNotSold, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Product{isSold: tt.isSold}

			err := p.UnSell()

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("UnSell() with isSold=%v: err = %v, want %v", tt.isSold, err, tt.wantErr)
			}
			if p.isSold != tt.wantIsSold {
				t.Errorf("UnSell() with isSold=%v: isSold after = %v, want %v", tt.isSold, p.isSold, tt.wantIsSold)
			}
		})
	}
}

// В каждой строке нарушено ровно одно условие: иначе при удалении проверки
// из кода строка всё равно упадёт на другой и тест этого не заметит.
func TestProduct_New(t *testing.T) {
	tests := []struct {
		name        string
		productID   ProductID
		productName string
		price       int64
		shipmentID  shipment.ID
		wantErr     error
	}{
		{"correct", "p1", "Boris", 123123, "s1", nil},
		{"price one kopeck", "p1", "Boris", 1, "s1", nil},

		{"empty product id", "", "Boris", 123123, "s1", ErrProductInvalid},
		{"empty name", "p1", "", 123123, "s1", ErrProductInvalid},
		{"whitespace name", "p1", "     ", 123123, "s1", ErrProductInvalid},
		{"zero price", "p1", "Boris", 0, "s1", ErrProductInvalid},
		{"negative price", "p1", "Boris", -1, "s1", ErrProductInvalid},
		{"empty shipment id", "p1", "Boris", 123123, "", ErrProductInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := New(tt.productID, tt.productName, tt.price, "Zara", "blue", tt.shipmentID)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("New(id=%q, name=%q, price=%d, shipment=%q): err = %v, want %v",
					tt.productID, tt.productName, tt.price, tt.shipmentID, err, tt.wantErr)
			}

			if tt.wantErr != nil {
				if p != nil {
					t.Errorf("New() returned %+v together with an error, want nil", p)
				}
				return
			}

			if p == nil {
				t.Fatal("New() returned nil without error")
			}
			if p.ID() != tt.productID || p.Name() != tt.productName ||
				p.PriceKopecks() != tt.price || p.ShipmentID() != tt.shipmentID {
				t.Errorf("New() stored wrong fields: %+v", p)
			}
			if p.IsSold() {
				t.Error("new product must not be sold")
			}
		})
	}
}
