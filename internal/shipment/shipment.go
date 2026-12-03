package shipment

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type ID string

type Shipment struct {
	id   ID
	date time.Time
}

func New(id ID, date time.Time) (*Shipment, error) {
	if id == "" {
		return nil, fmt.Errorf("invalid shipment id: %w", ErrShipmentInvalid)
	}
	if date.IsZero() {
		return nil, fmt.Errorf("invalid shipment date: %w", ErrShipmentInvalid)
	}
	return &Shipment{
		id:   id,
		date: date,
	}, nil
}
func RestoreShipment(id ID, date time.Time) *Shipment {
	return &Shipment{
		id:   id,
		date: date,
	}
}

func (s *Shipment) ID() ID {
	return s.id
}

func (s *Shipment) Date() time.Time {
	return s.date
}

func GenUUID() ID {
	return ID(uuid.New().String())
}
