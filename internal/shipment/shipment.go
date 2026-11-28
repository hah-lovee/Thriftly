package shipment

import "time"

type ID string

type Shipment struct {
	id   ID
	date time.Time
}

func (s *Shipment) ID() ID {
	return s.id
}
