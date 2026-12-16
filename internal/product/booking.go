package product

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/user"
)

type BookingID string
type BookingStatus string

const (
	BookingPending   BookingStatus = "pending"   // на рассмотрении
	BookingConfirmed BookingStatus = "confirmed" // подтверждена
	BookingRejected  BookingStatus = "rejected"  // отклонена
	BookingCancelled BookingStatus = "cancelled" // отменена
	BookingExpired   BookingStatus = "expired"   // просрочена
	BookingFulfilled BookingStatus = "fulfilled" // выкуплена

)

// IsValidBookingStatus сообщает, входит ли статус в множество допустимых
// значений брони (контракт 3.2). Используется для проверки внешнего ввода.
func IsValidBookingStatus(s BookingStatus) bool {
	switch s {
	case BookingPending,
		BookingConfirmed,
		BookingRejected,
		BookingCancelled,
		BookingExpired,
		BookingFulfilled:
		return true
	default:
		return false
	}
}

type Booking struct {
	id        BookingID
	productID ProductID
	status    BookingStatus
	userID    user.ID
	deadline  time.Time
}

func NewBooking(id BookingID, productId ProductID,
	userID user.ID, deadline time.Time,
	now time.Time) (*Booking, error) {
	if id == "" {
		return nil, fmt.Errorf("invalid id: %w", ErrBookingInvalid)
	}
	if productId == "" {
		return nil, fmt.Errorf("invalid product id: %w", ErrBookingInvalid)
	}
	if userID == "" {
		return nil, fmt.Errorf("invalid user id: %w", ErrBookingInvalid)
	}
	if !deadline.After(now) {
		return nil, fmt.Errorf("invalid deadline: %w", ErrBookingInvalid)
	}

	return &Booking{
		id:        id,
		productID: productId,
		status:    BookingPending,
		userID:    userID,
		deadline:  deadline,
	}, nil
}

// RestoreBooking собирает бронь из сохранённых данных как есть.
// Только для хранилища: проверок нет, для создания новых броней есть NewBooking.
func RestoreBooking(id BookingID, productID ProductID, userID user.ID,
	status BookingStatus, deadline time.Time) *Booking {
	return &Booking{
		id:        id,
		productID: productID,
		status:    status,
		userID:    userID,
		deadline:  deadline,
	}
}

func (b *Booking) ID() BookingID {
	return b.id
}
func (b *Booking) ProductID() ProductID {
	return b.productID
}

func (b *Booking) Status() BookingStatus {
	return b.status
}

func (b *Booking) UserID() user.ID {
	return b.userID
}

func (b *Booking) Deadline() time.Time {
	return b.deadline
}

func (b *Booking) Confirm(now time.Time) error {
	if b.status != BookingPending {
		return ErrBookingInvalidStatusTransition
	}
	if !b.deadlinePassed(now) {
		b.status = BookingConfirmed
		return nil
	}
	return ErrBookingDeadlinePassed

}

func (b *Booking) Reject(now time.Time) error {
	if b.status != BookingPending {
		return ErrBookingInvalidStatusTransition
	}
	if b.deadlinePassed(now) {
		return ErrBookingDeadlinePassed
	}
	b.status = BookingRejected
	return nil
}

func (b *Booking) Cancel() error {
	if b.status == BookingConfirmed || b.status == BookingPending {
		b.status = BookingCancelled
		return nil
	}
	return ErrBookingInvalidStatusTransition
}

func (b *Booking) Expire(now time.Time) error {
	if b.status == BookingPending || b.status == BookingConfirmed {
		if b.deadlinePassed(now) {
			b.status = BookingExpired
			return nil
		}
		return ErrBookingNotExpired
	}
	return ErrBookingInvalidStatusTransition
}

func (b *Booking) Fulfill(now time.Time) error {
	if b.status == BookingConfirmed {
		if b.deadlinePassed(now) {
			return ErrBookingDeadlinePassed
		}
		b.status = BookingFulfilled
		return nil
	}
	return ErrBookingInvalidStatusTransition
}

func (b *Booking) IsActive(now time.Time) bool {
	activeStatus := b.status == BookingPending || b.status == BookingConfirmed
	return activeStatus && !b.deadlinePassed(now)
}

func (b *Booking) deadlinePassed(now time.Time) bool {
	return now.After(b.deadline)
}

func GenBookingID() BookingID {
	return BookingID(uuid.New().String())
}
