package product

import (
	"errors"

	"testing"
	"time"

	"github.com/hah-lovee/Thriftly/internal/user"
)

// moments — три момента времени относительно testDeadline
// (testDeadline объявлен в booking_test.go).
// «Ровно в дедлайн» нужен везде, где результат зависит от времени:
// именно на границе чаще всего ошибаются.
var moments = []struct {
	name string
	now  time.Time
}{
	{"before deadline", testDeadline.Add(-time.Second)},
	{"at deadline", testDeadline},
	{"after deadline", testDeadline.Add(time.Second)},
}

// checkTransition сверяет ошибку и статус ПОСЛЕ вызова.
// Имя метода передаётся параметром, чтобы при копировании тестов
// в сообщении не осталось названия чужого метода.
// t.Helper() заставляет Go показывать в отчёте строку вызова в тесте,
// а не строку внутри этой функции.
func checkTransition(t *testing.T, method string, from BookingStatus, err, wantErr error, got, wantStatus BookingStatus) {
	t.Helper()

	if !errors.Is(err, wantErr) {
		t.Errorf("%s() from %q: err = %v, want %v", method, from, err, wantErr)
	}
	if got != wantStatus {
		t.Errorf("%s() from %q: status = %q, want %q", method, from, got, wantStatus)
	}
}

var testDeadline = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

func TestBooking_IsActive(t *testing.T) {
	tests := []struct {
		name   string
		status BookingStatus
		now    time.Time
		want   bool
	}{
		{"pending before deadline", BookingPending, testDeadline.Add(-time.Second), true},
		{"pending exactly in deadline", BookingPending, testDeadline, true},
		{"pending after deadline", BookingPending, testDeadline.Add(time.Second), false},

		{"confirmed before deadline", BookingConfirmed, testDeadline.Add(-time.Second), true},
		{"confirmed exactly in deadline", BookingConfirmed, testDeadline, true},
		{"confirmed after deadline", BookingConfirmed, testDeadline.Add(time.Second), false},

		{"rejected before deadline", BookingRejected, testDeadline.Add(-time.Second), false},
		{"rejected exactly in deadline", BookingRejected, testDeadline, false},
		{"rejected after deadline", BookingRejected, testDeadline.Add(time.Second), false},

		{"cancelled before deadline", BookingCancelled, testDeadline.Add(-time.Second), false},
		{"cancelled exactly in deadline", BookingCancelled, testDeadline, false},
		{"cancelled after deadline", BookingCancelled, testDeadline.Add(time.Second), false},

		{"expired before deadline", BookingExpired, testDeadline.Add(-time.Second), false},
		{"expired exactly in deadline", BookingExpired, testDeadline, false},
		{"expired after deadline", BookingExpired, testDeadline.Add(time.Second), false},

		{"fulfilled before deadline", BookingFulfilled, testDeadline.Add(-time.Second), false},
		{"fulfilled exactly in deadline", BookingFulfilled, testDeadline, false},
		{"fulfilled after deadline", BookingFulfilled, testDeadline.Add(time.Second), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Booking{
				status:   tt.status,
				deadline: testDeadline,
			}
			got := b.IsActive(tt.now)

			if got != tt.want {
				t.Errorf("IsActive() status=%q now=%v: got %v, want %v", tt.status, tt.now, got, tt.want)
			}
		})
	}
}

func TestBooking_Confirm(t *testing.T) {
	tests := []struct {
		name       string
		from       BookingStatus
		now        time.Time
		wantErr    error
		wantStatus BookingStatus
	}{
		{"pending before deadline", BookingPending, testDeadline.Add(-time.Second), nil, BookingConfirmed},
		{"pending exactly in deadline", BookingPending, testDeadline, nil, BookingConfirmed},
		{"pending after deadline", BookingPending, testDeadline.Add(time.Second), ErrBookingDeadlinePassed, BookingPending},

		{"confirmed before deadline", BookingConfirmed, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingConfirmed},
		{"confirmed exactly in deadline", BookingConfirmed, testDeadline, ErrBookingInvalidStatusTransition, BookingConfirmed},
		{"confirmed after deadline", BookingConfirmed, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingConfirmed},

		{"rejected before deadline", BookingRejected, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingRejected},
		{"rejected exactly in deadline", BookingRejected, testDeadline, ErrBookingInvalidStatusTransition, BookingRejected},
		{"rejected after deadline", BookingRejected, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingRejected},

		{"cancelled before deadline", BookingCancelled, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingCancelled},
		{"cancelled exactly in deadline", BookingCancelled, testDeadline, ErrBookingInvalidStatusTransition, BookingCancelled},
		{"cancelled after deadline", BookingCancelled, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingCancelled},

		{"expired before deadline", BookingExpired, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingExpired},
		{"expired exactly in deadline", BookingExpired, testDeadline, ErrBookingInvalidStatusTransition, BookingExpired},
		{"expired after deadline", BookingExpired, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingExpired},

		{"fulfilled before deadline", BookingFulfilled, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingFulfilled},
		{"fulfilled exactly in deadline", BookingFulfilled, testDeadline, ErrBookingInvalidStatusTransition, BookingFulfilled},
		{"fulfilled after deadline", BookingFulfilled, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingFulfilled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := Booking{status: tt.from, deadline: testDeadline}

			err := b.Confirm(tt.now)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Confirm() from %q: err = %v, want %v", tt.from, err, tt.wantErr)
			}

			if b.status != tt.wantStatus {
				t.Errorf("Confirm() from %q: status = %q, want %q", tt.from, b.status, tt.wantStatus)
			}

		})
	}
}

func TestBooking_Reject(t *testing.T) {
	tests := []struct {
		name       string
		from       BookingStatus
		now        time.Time
		wantErr    error
		wantStatus BookingStatus
	}{
		{"pending before deadline", BookingPending, testDeadline.Add(-time.Second), nil, BookingRejected},
		{"pending exactly in deadline", BookingPending, testDeadline, nil, BookingRejected},
		{"pending after deadline", BookingPending, testDeadline.Add(time.Second), ErrBookingDeadlinePassed, BookingPending},

		{"confirmed before deadline", BookingConfirmed, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingConfirmed},
		{"confirmed exactly in deadline", BookingConfirmed, testDeadline, ErrBookingInvalidStatusTransition, BookingConfirmed},
		{"confirmed after deadline", BookingConfirmed, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingConfirmed},

		{"rejected before deadline", BookingRejected, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingRejected},
		{"rejected exactly in deadline", BookingRejected, testDeadline, ErrBookingInvalidStatusTransition, BookingRejected},
		{"rejected after deadline", BookingRejected, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingRejected},

		{"cancelled before deadline", BookingCancelled, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingCancelled},
		{"cancelled exactly in deadline", BookingCancelled, testDeadline, ErrBookingInvalidStatusTransition, BookingCancelled},
		{"cancelled after deadline", BookingCancelled, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingCancelled},

		{"expired before deadline", BookingExpired, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingExpired},
		{"expired exactly in deadline", BookingExpired, testDeadline, ErrBookingInvalidStatusTransition, BookingExpired},
		{"expired after deadline", BookingExpired, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingExpired},

		{"fulfilled before deadline", BookingFulfilled, testDeadline.Add(-time.Second), ErrBookingInvalidStatusTransition, BookingFulfilled},
		{"fulfilled exactly in deadline", BookingFulfilled, testDeadline, ErrBookingInvalidStatusTransition, BookingFulfilled},
		{"fulfilled after deadline", BookingFulfilled, testDeadline.Add(time.Second), ErrBookingInvalidStatusTransition, BookingFulfilled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := Booking{status: tt.from, deadline: testDeadline}

			err := b.Reject(tt.now)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Reject() from %q: err = %v, want %v", tt.from, err, tt.wantErr)
			}

			if b.status != tt.wantStatus {
				t.Errorf("Reject() from %q: status = %q, want %q", tt.from, b.status, tt.wantStatus)
			}

		})
	}
}

// --- Fulfill: выкупить можно только подтверждённую бронь, и только в срок ---
func TestBooking_Fulfill(t *testing.T) {
	tests := []struct {
		name       string
		from       BookingStatus
		now        time.Time
		wantErr    error
		wantStatus BookingStatus
	}{
		{"confirmed before deadline", BookingConfirmed, testDeadline.Add(-time.Second), nil, BookingFulfilled},
		{"confirmed at deadline", BookingConfirmed, testDeadline, nil, BookingFulfilled},
		{"confirmed after deadline", BookingConfirmed, testDeadline.Add(time.Second), ErrBookingDeadlinePassed, BookingConfirmed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Booking{status: tt.from, deadline: testDeadline}

			err := b.Fulfill(tt.now)

			checkTransition(t, "Fulfill", tt.from, err, tt.wantErr, b.status, tt.wantStatus)
		})
	}
}

// Из любого другого статуса выкупить нельзя, в том числе из Pending:
// решение — сначала админ подтверждает бронь, потом продаёт.
func TestBooking_Fulfill_ForbiddenStatuses(t *testing.T) {
	forbidden := []BookingStatus{BookingPending, BookingRejected, BookingCancelled, BookingExpired, BookingFulfilled}

	for _, from := range forbidden {
		for _, m := range moments {
			t.Run(string(from)+" "+m.name, func(t *testing.T) {
				b := &Booking{status: from, deadline: testDeadline}

				err := b.Fulfill(m.now)

				checkTransition(t, "Fulfill", from, err, ErrBookingInvalidStatusTransition, b.status, from)
			})
		}
	}
}

// --- Expire: закрыть можно активную бронь, но только когда срок ВЫШЕЛ ---
func TestBooking_Expire(t *testing.T) {
	tests := []struct {
		name       string
		from       BookingStatus
		now        time.Time
		wantErr    error
		wantStatus BookingStatus
	}{
		{"pending before deadline", BookingPending, testDeadline.Add(-time.Second), ErrBookingNotExpired, BookingPending},
		// Ровно в дедлайн бронь ещё активна (IsActive == true), закрывать её рано.
		// Если Expire и IsActive разойдутся на границе, товар на секунду окажется
		// и «свободным», и с активной бронью.
		{"pending at deadline", BookingPending, testDeadline, ErrBookingNotExpired, BookingPending},
		{"pending after deadline", BookingPending, testDeadline.Add(time.Second), nil, BookingExpired},

		{"confirmed before deadline", BookingConfirmed, testDeadline.Add(-time.Second), ErrBookingNotExpired, BookingConfirmed},
		{"confirmed at deadline", BookingConfirmed, testDeadline, ErrBookingNotExpired, BookingConfirmed},
		{"confirmed after deadline", BookingConfirmed, testDeadline.Add(time.Second), nil, BookingExpired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Booking{status: tt.from, deadline: testDeadline}

			err := b.Expire(tt.now)

			checkTransition(t, "Expire", tt.from, err, tt.wantErr, b.status, tt.wantStatus)
		})
	}
}

// Из конечных статусов Expire не работает. В том числе из Expired:
// повторный вызов возвращает ошибку, а не молча «успех» (не идемпотентно),
// поэтому фоновая задача должна выбирать для закрытия только активные брони.
func TestBooking_Expire_ForbiddenStatuses(t *testing.T) {
	forbidden := []BookingStatus{BookingRejected, BookingCancelled, BookingExpired, BookingFulfilled}

	for _, from := range forbidden {
		for _, m := range moments {
			t.Run(string(from)+" "+m.name, func(t *testing.T) {
				b := &Booking{status: from, deadline: testDeadline}

				err := b.Expire(m.now)

				checkTransition(t, "Expire", from, err, ErrBookingInvalidStatusTransition, b.status, from)
			})
		}
	}
}

// Cancel не принимает now: клиент может отменить бронь и после дедлайна
// (она станет «отменена» вместо «истекла», это безвредно).
// Это решение принято осознанно, не «чините» его без обсуждения.
func TestBooking_Cancel(t *testing.T) {
	tests := []struct {
		name       string
		from       BookingStatus
		wantErr    error
		wantStatus BookingStatus
	}{
		{"pending", BookingPending, nil, BookingCancelled},
		{"confirmed", BookingConfirmed, nil, BookingCancelled},

		{"rejected", BookingRejected, ErrBookingInvalidStatusTransition, BookingRejected},
		{"cancelled", BookingCancelled, ErrBookingInvalidStatusTransition, BookingCancelled},
		{"expired", BookingExpired, ErrBookingInvalidStatusTransition, BookingExpired},
		{"fulfilled", BookingFulfilled, ErrBookingInvalidStatusTransition, BookingFulfilled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &Booking{status: tt.from, deadline: testDeadline}

			err := b.Cancel()

			checkTransition(t, "Cancel", tt.from, err, tt.wantErr, b.status, tt.wantStatus)
		})
	}
}

func TestBooking_NewBooking(t *testing.T) {
	tests := []struct {
		name      string
		id        BookingID
		productId ProductID
		userId    user.ID
		deadline  time.Time
		now       time.Time
		wantErr   error
	}{
		{"correct", "1232", "12321", "12321", moments[2].now, moments[1].now, nil},
		{"empty id", "", "12321", "12321", moments[2].now, moments[1].now, ErrBookingInvalid},
		{"empty productId", "1232", "", "12321", moments[2].now, moments[1].now, ErrBookingInvalid},
		{"empty userId", "1232", "12321", "", moments[2].now, moments[1].now, ErrBookingInvalid},
		{"deadline after now", "1232", "12321", "12321", moments[1].now, moments[0].now, nil},
		{"deadline before now", "1232", "12321", "12321", moments[1].now, moments[2].now, ErrBookingInvalid},
		{"deadline at now", "1232", "12321", "12321", moments[2].now, moments[2].now, ErrBookingInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			_, gotErr := NewBooking(tt.id, tt.productId, tt.userId, tt.deadline, tt.now)

			if !errors.Is(gotErr, tt.wantErr) {
				t.Errorf("NewBooking() with id=%s, productId=%s, userid=%s, deadline=%s, now=%s, wantErr=%v, got=%v",
					tt.id, tt.productId, tt.userId, tt.deadline, tt.now, tt.wantErr, gotErr)
			}
		})
	}
}

// Бронь можно восстановить в любом статусе, в отличие от NewBooking,
// который всегда создаёт BookingPending.
func TestRestoreBooking(t *testing.T) {
	statuses := []BookingStatus{
		BookingPending, BookingConfirmed, BookingRejected,
		BookingCancelled, BookingExpired, BookingFulfilled,
	}

	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			b := RestoreBooking("b1", "p1", "u1", status, testDeadline)

			if b.ID() != "b1" {
				t.Errorf("ID() = %q, want %q", b.ID(), "b1")
			}
			if b.ProductID() != "p1" {
				t.Errorf("ProductID() = %q, want %q", b.ProductID(), "p1")
			}
			if b.UserID() != "u1" {
				t.Errorf("UserID() = %q, want %q", b.UserID(), "u1")
			}
			if b.Status() != status {
				t.Errorf("Status() = %q, want %q", b.Status(), status)
			}
			if !b.Deadline().Equal(testDeadline) {
				t.Errorf("Deadline() = %v, want %v", b.Deadline(), testDeadline)
			}
		})
	}
}

// Восстановленная бронь ведёт себя как обычная: из Confirmed её можно выкупить.
func TestRestoreBooking_CanContinueLifecycle(t *testing.T) {
	b := RestoreBooking("b1", "p1", "u1", BookingConfirmed, testDeadline)

	if err := b.Fulfill(testDeadline.Add(-time.Second)); err != nil {
		t.Fatalf("Fulfill() on restored confirmed booking: %v", err)
	}
	if b.Status() != BookingFulfilled {
		t.Errorf("Status() = %q, want %q", b.Status(), BookingFulfilled)
	}
}

// NewBooking создаёт бронь в статусе pending и сохраняет переданные поля:
// до дедлайна бронь активна.
func TestNewBooking_InitialState(t *testing.T) {
	id := BookingID("b1")
	productID := ProductID("p1")
	userID := user.ID("u1")
	deadline := testDeadline
	now := testDeadline.Add(-time.Hour)

	b, err := NewBooking(id, productID, userID, deadline, now)
	if err != nil {
		t.Fatalf("NewBooking(): %v", err)
	}

	if b.ID() != id {
		t.Errorf("ID() = %q, want %q", b.ID(), id)
	}
	if b.ProductID() != productID {
		t.Errorf("ProductID() = %q, want %q", b.ProductID(), productID)
	}
	if b.UserID() != userID {
		t.Errorf("UserID() = %q, want %q", b.UserID(), userID)
	}
	if !b.Deadline().Equal(deadline) {
		t.Errorf("Deadline() = %v, want %v", b.Deadline(), deadline)
	}
	if b.Status() != BookingPending {
		t.Errorf("Status() = %q, want %q", b.Status(), BookingPending)
	}
	if !b.IsActive(now) {
		t.Error("IsActive() = false before deadline, want true")
	}
}

// При ошибке валидации бронь не создаётся: возвращается nil, а не
// частично заполненная бронь. В каждой строке нарушено ровно одно условие.
func TestNewBooking_ReturnsNilOnError(t *testing.T) {
	now := testDeadline.Add(-time.Hour)

	tests := []struct {
		name     string
		id       BookingID
		deadline time.Time
	}{
		{"empty id", "", testDeadline},
		{"deadline at now", "b1", now},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := NewBooking(tt.id, "p1", "u1", tt.deadline, now)

			if err == nil {
				t.Fatal("NewBooking(): err = nil, want error")
			}
			if b != nil {
				t.Errorf("NewBooking() returned %+v together with an error, want nil", b)
			}
		})
	}
}
