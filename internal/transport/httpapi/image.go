package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/product"
)

func (h *Handler) UploadImage(c *gin.Context) {
	ctx := c.Request.Context()

	idString := c.Param("id")
	id, err := uuid.Parse(idString)
	if err != nil {
		writeError(c, err)
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		writeError(c, err)
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		writeError(c, err)
		return
	}
	defer file.Close()

	img, err := h.service.UploadImage(ctx, product.ProductID(id.String()), file, fileHeader)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toImageDTO(img))
}
