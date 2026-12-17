package httpapi

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hah-lovee/Thriftly/internal/postgres"
	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/shop"
)

var (
	ErrNotAdmin           = errors.New("admin required")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrInvalidRequest     = errors.New("invalid request")
	ErrInvalidQueryParams = errors.New("invalid query params")
	ErrFileSizeTooBig     = errors.New("file size too big")
)

func writeError(c *gin.Context, err error) {
	status, code, msg := http.StatusInternalServerError, "internal", "Внутренняя ошибка"
	switch {
	// product errors
	case errors.Is(err, product.ErrProductNotFound):
		status, code, msg = http.StatusNotFound, "product_not_found", "Товар не найден"
	case errors.Is(err, product.ErrProductAlreadySold):
		status, code, msg = http.StatusConflict, "product_already_sold", "Товар уже выкуплен"
	case errors.Is(err, product.ErrProductAlreadyBooked):
		status, code, msg = http.StatusConflict, "product_already_booked", "Товар уже забронирован"
	case errors.Is(err, product.ErrProductInvalidStatusTransition):
		status, code, msg = http.StatusConflict, "product_invalid_status_transition", "Невыполнимая операция над товаром"
	case errors.Is(err, product.ErrProductNotSold):
		status, code, msg = http.StatusConflict, "product_not_sold", "Товар не продан"
	case errors.Is(err, product.ErrProductInvalid):
		status, code, msg = http.StatusBadRequest, "product_data_invalid", "Неправильные данные товара"

	// booking errors
	case errors.Is(err, product.ErrBookingInvalidStatusTransition):
		status, code, msg = http.StatusConflict, "booking_invalid_status_transition", "Невыполнимая операция над бронью"
	case errors.Is(err, product.ErrBookingNotExpired):
		status, code, msg = http.StatusConflict, "booking_not_expired", "Срок действия брони не истек"
	case errors.Is(err, product.ErrBookingDeadlinePassed):
		status, code, msg = http.StatusConflict, "booking_deadline_passed", "Срок действия брони истек"
	case errors.Is(err, product.ErrBookingInvalid):
		status, code, msg = http.StatusBadRequest, "booking_data_invalid", "Неправильные данные брони"
	case errors.Is(err, product.ErrBookingNotFound):
		status, code, msg = http.StatusNotFound, "booking_not_found", "Бронь не найдена"
	case errors.Is(err, product.ErrTooMuchPhotos):
		status, code, msg = http.StatusBadRequest, "too_much_photos", "Слишком много фотографий"

	// shipment errors
	case errors.Is(err, shipment.ErrShipmentNotFound):
		status, code, msg = http.StatusNotFound, "shipment_not_found", "Завоз не найден"
	case errors.Is(err, postgres.ErrShipmentAlreadyExists):
		status, code, msg = http.StatusConflict, "shipment_already_exists", "Завоз уже существует"

	// httpapi
	case errors.Is(err, ErrNotAdmin):
		status, code, msg = http.StatusForbidden, "forbidden", "Недостаточно прав"
	case errors.Is(err, ErrUnauthorized):
		status, code, msg = http.StatusUnauthorized, "unauthorized", "Неавторизованный запрос"
	case errors.Is(err, ErrInvalidRequest), errors.Is(err, shop.ErrInvalidImage):
		status, code, msg = http.StatusBadRequest, "invalid_request", "Некорректный запрос"
	case errors.Is(err, ErrInvalidQueryParams):
		status, code, msg = http.StatusBadRequest, "invalid_request", "Некорректные параметры запроса"
	case errors.Is(err, postgres.ErrUserNotFound):
		status, code, msg = http.StatusNotFound, "user_not_found", "Пользователь не найден"
	case errors.Is(err, ErrFileSizeTooBig):
		status, code, msg = http.StatusRequestEntityTooLarge, "file_size_too_big", "Слишком большой размер файла"

	// shop
	case errors.Is(err, shop.ErrBookingNotOwner):
		status, code, msg = http.StatusForbidden, "forbidden", "Недостаточно прав"

	default:
		log.Printf("unexpected error: %v", err) // настоящую причину пишем в лог
	}
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": msg}})
}
