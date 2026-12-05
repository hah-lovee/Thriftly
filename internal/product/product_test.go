package product

import (
	"errors"
	"slices"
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

// Restore не проверяет и не меняет данные: геттеры возвращают ровно то,
// что положили. Главное здесь isSold: именно его терял бы Restore,
// если бы флаг не передавался параметром.
func TestRestoreProduct(t *testing.T) {
	tests := []struct {
		name   string
		isSold bool
	}{
		{"not sold", false},
		{"sold", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := RestoreProduct("p1", "Boris", 12300, "Zara", "blue dress", tt.isSold, "s1", []string{})

			if p.ID() != "p1" {
				t.Errorf("ID() = %q, want %q", p.ID(), "p1")
			}
			if p.Name() != "Boris" {
				t.Errorf("Name() = %q, want %q", p.Name(), "Boris")
			}
			if p.PriceKopecks() != 12300 {
				t.Errorf("PriceKopecks() = %d, want %d", p.PriceKopecks(), 12300)
			}
			if p.Production() != "Zara" {
				t.Errorf("Production() = %q, want %q", p.Production(), "Zara")
			}
			if p.Description() != "blue dress" {
				t.Errorf("Description() = %q, want %q", p.Description(), "blue dress")
			}
			if p.ShipmentID() != "s1" {
				t.Errorf("ShipmentID() = %q, want %q", p.ShipmentID(), "s1")
			}
			if p.IsSold() != tt.isSold {
				t.Errorf("IsSold() = %v, want %v", p.IsSold(), tt.isSold)
			}
		})
	}
}

// В отличие от New, Restore доверяет данным и ничего не проверяет.
func TestRestoreProduct_DoesNotValidate(t *testing.T) {
	p := RestoreProduct("", "", 0, "", "", false, "", []string{})

	if p == nil {
		t.Fatal("RestoreProduct() returned nil")
	}
}

// Photos() возвращает копию: мутация возвращённого среза
// не должна менять внутреннее состояние товара.
func TestProduct_Photos_ReturnsCopy(t *testing.T) {
	p := RestoreProduct("p1", "Boris", 12300, "Zara", "blue", false, "s1", []string{"a.jpg", "b.jpg"})

	got := p.Photos()
	got[0] = "hacked.jpg"

	want := []string{"a.jpg", "b.jpg"}
	if after := p.Photos(); !slices.Equal(after, want) {
		t.Errorf("Photos() after mutation of returned slice = %v, want %v", after, want)
	}
}

// RestoreProduct копирует входной срез: мутация исходника после вызова
// не должна менять товар.
func TestRestoreProduct_Photos_CopyOfInput(t *testing.T) {
	src := []string{"a.jpg", "b.jpg"}
	p := RestoreProduct("p1", "Boris", 12300, "Zara", "blue", false, "s1", src)

	src[0] = "changed.jpg"

	want := []string{"a.jpg", "b.jpg"}
	if got := p.Photos(); !slices.Equal(got, want) {
		t.Errorf("Photos() = %v, want %v", got, want)
	}
}

// Список фотографий никогда не nil: пустой список — пустой срез.
// Для JSON-ответов null в массивах запрещён контрактом.
func TestProduct_Photos_NeverNil(t *testing.T) {
	tests := []struct {
		name   string
		create func(t *testing.T) *Product
	}{
		{"New", func(t *testing.T) *Product {
			p, err := New("p1", "Boris", 100, "Zara", "blue", "s1")
			if err != nil {
				t.Fatalf("New(): %v", err)
			}
			return p
		}},
		{"RestoreProduct with nil photos", func(t *testing.T) *Product {
			return RestoreProduct("p1", "Boris", 100, "Zara", "blue", false, "s1", nil)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.create(t)

			got := p.Photos()
			if got == nil {
				t.Error("Photos() = nil, want empty non-nil slice")
			}
			if len(got) != 0 {
				t.Errorf("Photos() = %v, want empty", got)
			}
		})
	}
}

func TestProduct_GenUUID(t *testing.T) {
	a := GenUUID()
	b := GenUUID()

	if a == "" {
		t.Error("GenUUID() returned empty id")
	}
	if a == b {
		t.Errorf("GenUUID() returned the same id twice: %q", a)
	}
}
