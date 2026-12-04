package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type CreateShipmentRequest struct {
	Date string `json:"date"`
}

func (h *Handler) createShipment(c *gin.Context) {
	var request CreateShipmentRequest

	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	date, err := time.Parse(time.RFC3339, request.Date)
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	createdShipment, err := h.service.CreateShipment(c.Request.Context(), date)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusCreated, toShipmentDTO(createdShipment))

}
