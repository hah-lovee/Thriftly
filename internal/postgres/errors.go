package postgres

import "errors"

var (
	ErrUserNotFound = errors.New("user not found")

	ErrShipmentNotFound      = errors.New("shipment not found")
	ErrShipmentAlreadyExists = errors.New("shipment already exists")
)
