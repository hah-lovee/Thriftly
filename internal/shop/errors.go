package shop

import "errors"

var (
	ErrBookingNotOwner = errors.New("booking belongs to another user")
)
