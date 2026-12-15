package httpapi

import (
	"io"
	"mime/multipart"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/storage"
)

func CheckMIMEType(file multipart.File) bool {
	buffer := make([]byte, 512)
	n, _ := file.Read(buffer)

	mimeType := http.DetectContentType(buffer[:n])

	file.Seek(0, io.SeekStart)

	return storage.AllowedMIMETypes[mimeType]
}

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

	// 10 << 20 => 10MB, max file size
	if fileHeader.Size > (10 << 20) {
		writeError(c, ErrFileSizeTooBig)
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		writeError(c, err)
		return
	}
	defer file.Close()

	if !CheckMIMEType(file) {
		writeError(c, ErrInvalidRequest)
		return
	}

	img, err := h.service.UploadImage(ctx, product.ProductID(id.String()), file, fileHeader)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toImageDTO(img))
}
