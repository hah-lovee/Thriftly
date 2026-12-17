package product

import "errors"

var (
	ErrProductNotFound                = errors.New("product not found")
	ErrProductAlreadySold             = errors.New("product already sold")
	ErrProductAlreadyBooked           = errors.New("product already booked")
	ErrProductInvalidStatusTransition = errors.New("invalid product status transition")
	ErrProductNotSold                 = errors.New("product is not sold")
	ErrProductInvalid                 = errors.New("product data is invalid")

	ErrBookingInvalidStatusTransition = errors.New("invalid booking status transition")
	ErrBookingNotExpired              = errors.New("booking is not expired")
	ErrBookingDeadlinePassed          = errors.New("booking deadline passed")
	ErrBookingInvalid                 = errors.New("booking data is invalid")
	ErrBookingNotFound                = errors.New("booking not found")

	ErrTooMuchPhotos = errors.New("too much photos")
)
