package postgres

import "errors"

var (
	ErrUserNotFound = errors.New("user not found")

	ErrShipmentAlreadyExists = errors.New("shipment already exists")
)
