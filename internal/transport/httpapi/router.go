package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/hah-lovee/Thriftly/internal/user"
)

func NewRouter(auth Authenticator, users UserStore, genID func() user.ID, handler *Handler, corsOrigin string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery()) //  превращает панику в хендлере в 500 вместо падения процесса

	r.GET("/healthz", handler.healthz)

	// CORS стоит перед авторизацией: preflight-запрос OPTIONS приходит
	// без заголовков авторизации и должен получать 204, а не 401.
	api := r.Group("/api", CORS(corsOrigin), Authorization(auth, users, genID))
	api.GET("/me", handler.me)
	api.GET("/products", handler.listProducts)
	api.GET("/products/:id", handler.getProduct)

	// Клиентские маршруты бронирования (любой авторизованный пользователь).
	api.POST("/products/:id/bookings", handler.createBooking)
	api.GET("/bookings/my", handler.listMyBookings)
	api.POST("/bookings/:id/cancel", handler.cancelBooking)

	admin := api.Group("", RequireAdmin())
	admin.POST("/shipments/:id/products", handler.createProduct)
	admin.POST("/shipments", handler.createShipment)
	admin.POST("/products/:id/photos", handler.UploadImage)

	// Админские маршруты бронирования.
	admin.GET("/bookings", handler.listAllBookings)
	admin.POST("/bookings/:id/confirm", handler.confirmBooking)
	admin.POST("/bookings/:id/reject", handler.rejectBooking)

	return r
}

// CORS возвращает middleware с политикой из контракта (раздел 7).
// Origin берётся из конфигурации; если он не задан, заголовки не выставляются
// (в dev фронт ходит через прокси и CORS не нужен). Звёздочка не используется.
func CORS(allowOrigin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if allowOrigin != "" {
			c.Header("Access-Control-Allow-Origin", allowOrigin)
			c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, X-Telegram-ID, X-Telegram-Username, Authorization")
			c.Header("Access-Control-Allow-Credentials", "false")
			c.Header("Access-Control-Max-Age", "600")
		}
		if allowOrigin != "" && c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
