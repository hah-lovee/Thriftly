package httpapi

import (
	"github.com/gin-gonic/gin"
	"github.com/hah-lovee/Thriftly/internal/user"
)

func NewRouter(auth Authenticator, users UserStore, genID func() user.ID) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery()) //  превращает панику в хендлере в 500 вместо падения процесса

	r.GET("/healthz", healthz)

	api := r.Group("/api", Authorization(auth, users, genID))
	api.GET("/me", me)
	admin := api.Group("", RequireAdmin())
	_ = admin
	return r
}
