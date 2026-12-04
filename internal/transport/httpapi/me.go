package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *Handler) me(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		writeError(c, ErrUnauthorized)
		return
	}

	c.JSON(http.StatusOK, gin.H{"id": principal.userID, "isAdmin": principal.isAdmin})
}
