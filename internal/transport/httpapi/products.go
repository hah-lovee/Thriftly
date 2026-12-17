package httpapi

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/shop"
)

func (h *Handler) createProduct(c *gin.Context) {
	shipmentID := c.Param("id")
	id, err := uuid.Parse(shipmentID)
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	var request shop.CreateProductInput
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}
	p, err := h.service.CreateProduct(c.Request.Context(), shipment.ID(id.String()), request)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusCreated, toProductDTO(shop.ProductListItem{Product: p, HasActiveBooking: false}, h.mediaBaseURL))

}

func (h *Handler) listProducts(c *gin.Context) {
	limit, err := strconv.Atoi(c.Query("limit"))
	if err != nil {
		writeError(c, ErrInvalidQueryParams)
		return
	}

	offset, err := strconv.Atoi(c.Query("offset"))
	if err != nil {
		writeError(c, ErrInvalidQueryParams)
		return
	}

	if limit <= 0 || offset < 0 {
		writeError(c, ErrInvalidQueryParams)
		return
	}
	filter := shop.ProductFilter{Limit: limit, Offset: offset}
	items, err := h.service.ListProducts(c.Request.Context(), filter)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, toProductListDTO(items, h.mediaBaseURL))
}

func (h *Handler) getProduct(c *gin.Context) {
	idString := c.Param("id")
	id, err := uuid.Parse(idString)
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}
	productID := product.ProductID(id.String())

	item, err := h.service.GetProduct(c.Request.Context(), productID)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toProductDTO(item, h.mediaBaseURL))
}
