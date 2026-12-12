package httpapi

import (
	"github.com/gin-gonic/gin"
	"github.com/hah-lovee/Thriftly/internal/user"
)

func NewRouter(auth Authenticator, users UserStore, genID func() user.ID, handler *Handler) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery()) //  превращает панику в хендлере в 500 вместо падения процесса

	r.GET("/healthz", handler.healthz)

	api := r.Group("/api", Authorization(auth, users, genID))
	api.GET("/me", handler.me)
	api.GET("/products", handler.listProducts)
	api.GET("/products/:id", handler.getProduct)

	admin := api.Group("", RequireAdmin())
	admin.POST("/shipments/:id/products", handler.createProduct)
	admin.POST("/shipments", handler.createShipment)
	admin.POST("/products/:id/photos", handler.UploadImage)

	return r
}
