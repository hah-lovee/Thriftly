package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/product"
)

const (
	maxImageSize      int64 = 10 << 20
	maxUploadBodySize int64 = maxImageSize + (1 << 20) // multipart overhead
)

func (h *Handler) UploadImage(c *gin.Context) {
	ctx := c.Request.Context()

	idString := c.Param("id")
	id, err := uuid.Parse(idString)
	if err != nil {
		writeError(c, ErrInvalidRequest)
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBodySize)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(c, ErrFileSizeTooBig)
			return
		}
		writeError(c, ErrInvalidRequest)
		return
	}

	if fileHeader.Size > maxImageSize {
		writeError(c, ErrFileSizeTooBig)
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		writeError(c, ErrInvalidRequest)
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
