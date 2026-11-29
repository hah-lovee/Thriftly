package httpapi

import "github.com/gin-gonic/gin"

func NewRouter() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery()) //  превращает панику в хендлере в 500 вместо падения процесса

	r.GET("/healthz", healthz)
	return r
}
