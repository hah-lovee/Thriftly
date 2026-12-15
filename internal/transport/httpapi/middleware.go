package httpapi

import (
	"github.com/gin-gonic/gin"
	"github.com/hah-lovee/Thriftly/internal/user"
)

const principalKey = "principal"

func Authorization(auth Authenticator, users UserStore, genID func() user.ID) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, err := auth.RecognizeUser(c.Request)

		if err != nil {
			writeError(c, err)
			c.Abort()
			return
		}
		u, err := users.GetOrCreateByTelegramID(c.Request.Context(), identity.TelegramID, identity.Username, genID())
		if err != nil {
			writeError(c, err)
			c.Abort()
			return
		}

		c.Set(principalKey, newPrincipal(u))
		c.Next()
	}
}

func principalFrom(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(principalKey)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}

func RequireAdmin() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		p, ok := principalFrom(ctx)
		if !ok {
			writeError(ctx, ErrUnauthorized)
			ctx.Abort()
			return
		}
		if !p.isAdmin {
			writeError(ctx, ErrNotAdmin)
			ctx.Abort()
			return
		}
	}
}
