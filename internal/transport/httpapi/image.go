package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) UploadImage(c *gin.Context) {
	fileHeader, err := c.FormFile("image")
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

	err = h.service.UploadImage(c.Request.Context(), file, fileHeader)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, nil)
}
