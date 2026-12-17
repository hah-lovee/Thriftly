package httpapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shop"
)

// Ограничения пагинации — контракт 1.4.
const (
	defaultListLimit = 20
	maxListLimit     = 100
)

// parsePagination разбирает query-параметры limit и offset (контракт 1.4):
// limit — по умолчанию 20, максимум 100; offset — по умолчанию 0, не меньше 0.
// Некорректные значения дают ErrInvalidQueryParams, который хендлер
// превращает в 400 invalid_request.
func parsePagination(c *gin.Context) (limit, offset int, err error) {
	if limitStr := c.Query("limit"); limitStr == "" {
		limit = defaultListLimit
	} else {
		limit, err = strconv.Atoi(limitStr)
		if err != nil || limit < 0 {
			return 0, 0, ErrInvalidQueryParams
		}
		if limit > maxListLimit {
			limit = maxListLimit
		}
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		offset, err = strconv.Atoi(offsetStr)
		if err != nil || offset < 0 {
			return 0, 0, ErrInvalidQueryParams
		}
	}

	return limit, offset, nil
}

// createBooking обрабатывает POST /api/products/{id}/bookings (контракт 4.7):
// заявка на бронь от любого авторизованного пользователя. 201 → Booking (3.2).
func (h *Handler) createBooking(c *gin.Context) {
	productID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	principal, ok := principalFrom(c)
	if !ok {
		writeError(c, ErrUnauthorized)
		return
	}

	booking, err := h.service.Book(
		c.Request.Context(),
		principal.userID,
		product.ProductID(productID.String()),
	)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusCreated, toBookingDTO(booking))
}

// listMyBookings обрабатывает GET /api/bookings/my (контракт 4.8):
// свои брони с настоящими статусами, без схлопывания. 200 → {items, hasMore}.
func (h *Handler) listMyBookings(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		writeError(c, ErrUnauthorized)
		return
	}

	limit, offset, err := parsePagination(c)
	if err != nil {
		writeError(c, err)
		return
	}

	result, err := h.service.ListMy(
		c.Request.Context(),
		principal.userID,
		shop.BookingFilter{Limit: limit, Offset: offset},
	)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toBookingListDTO(result))
}

// cancelBooking обрабатывает POST /api/bookings/{id}/cancel (контракт 4.9):
// автор отменяет свою бронь. Проверка владения — в сервисе (чужая → 403).
func (h *Handler) cancelBooking(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		writeError(c, ErrUnauthorized)
		return
	}

	bookingID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	booking, err := h.service.Cancel(
		c.Request.Context(),
		principal.userID,
		product.BookingID(bookingID.String()),
	)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toBookingDTO(booking))
}

// listAllBookings обрабатывает GET /api/bookings (контракт 4.10):
// очередь заявок для админа, с вложенными user и product. 200 → {items, hasMore}.
func (h *Handler) listAllBookings(c *gin.Context) {
	limit, offset, err := parsePagination(c)
	if err != nil {
		writeError(c, err)
		return
	}

	filter := shop.BookingFilter{Limit: limit, Offset: offset}
	if statusParam := c.Query("status"); statusParam != "" {
		if !product.IsValidBookingStatus(product.BookingStatus(statusParam)) {
			writeError(c, ErrInvalidQueryParams)
			return
		}
		status := product.BookingStatus(statusParam)
		filter.Status = &status
	}

	result, err := h.service.ListAll(c.Request.Context(), filter)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toAdminBookingListDTO(result))
}

// confirmBooking обрабатывает POST /api/bookings/{id}/confirm (контракт 4.11):
// админ подтверждает заявку. Переход только pending → confirmed.
func (h *Handler) confirmBooking(c *gin.Context) {
	bookingID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	booking, err := h.service.Confirm(c.Request.Context(), product.BookingID(bookingID.String()))
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toBookingDTO(booking))
}

// rejectBooking обрабатывает POST /api/bookings/{id}/reject (контракт 4.12):
// админ отклоняет заявку. Переход только pending → rejected.
func (h *Handler) rejectBooking(c *gin.Context) {
	bookingID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	booking, err := h.service.Reject(c.Request.Context(), product.BookingID(bookingID.String()))
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toBookingDTO(booking))
}
