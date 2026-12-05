package shipment

import (
	"errors"
	"testing"
	"time"
)

var testDate = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

func TestShipment_New(t *testing.T) {
	tests := []struct {
		name    string
		id      ID
		date    time.Time
		wantErr error
	}{
		{"correct", "s1", testDate, nil},
		{"empty id", "", testDate, ErrShipmentInvalid},
		{"zero date", "s1", time.Time{}, ErrShipmentInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := New(tt.id, tt.date)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("New(id=%q, date=%v): err = %v, want %v", tt.id, tt.date, err, tt.wantErr)
			}

			if tt.wantErr != nil {
				if s != nil {
					t.Errorf("New() returned %+v together with an error, want nil", s)
				}
				return
			}

			if s == nil {
				t.Fatal("New() returned nil without error")
			}
			if s.ID() != tt.id {
				t.Errorf("ID() = %q, want %q", s.ID(), tt.id)
			}
			if !s.Date().Equal(tt.date) {
				t.Errorf("Date() = %v, want %v", s.Date(), tt.date)
			}
		})
	}
}

// Restore доверяет данным: геттеры возвращают ровно то, что положили.
func TestShipment_RestoreShipment(t *testing.T) {
	s := RestoreShipment("s1", testDate)

	if s.ID() != "s1" {
		t.Errorf("ID() = %q, want %q", s.ID(), "s1")
	}
	if !s.Date().Equal(testDate) {
		t.Errorf("Date() = %v, want %v", s.Date(), testDate)
	}
}

// В отличие от New, Restore не проверяет данные и не возвращает ошибку:
// невалидные поля проходят как есть, без паники.
func TestShipment_RestoreShipment_DoesNotValidate(t *testing.T) {
	s := RestoreShipment("", time.Time{})

	if s == nil {
		t.Fatal("RestoreShipment() returned nil")
	}
	if s.ID() != "" {
		t.Errorf("ID() = %q, want %q", s.ID(), "")
	}
	if !s.Date().IsZero() {
		t.Errorf("Date() = %v, want zero time", s.Date())
	}
}

func TestShipment_GenUUID(t *testing.T) {
	a := GenUUID()
	b := GenUUID()

	if a == "" {
		t.Error("GenUUID() returned empty id")
	}
	if a == b {
		t.Errorf("GenUUID() returned the same id twice: %q", a)
	}
}
