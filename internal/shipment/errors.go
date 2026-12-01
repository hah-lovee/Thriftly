package shipment

import "errors"

var (
	ErrShipmentInvalid  = errors.New("shipment data is invalid")
	ErrShipmentNotFound = errors.New("shipment not found")
)
