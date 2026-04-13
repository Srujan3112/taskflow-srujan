package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"taskflow/backend/internal/utils"
)

const contextKeyUserID = "user_id"

// AuthenticatedUserID returns the JWT subject user id when present.
func AuthenticatedUserID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(contextKeyUserID)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

// Authenticate enforces a valid Bearer JWT and stores claims on the Gin context.
func Authenticate(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		if h == "" {
			utils.Unauthorized(c)
			c.Abort()
			return
		}
		if len(h) < 8 || strings.ToLower(h[:7]) != "bearer " {
			utils.Unauthorized(c)
			c.Abort()
			return
		}
		raw := strings.TrimSpace(h[7:])
		claims, err := utils.ParseJWT(secret, raw)
		if err != nil {
			utils.Unauthorized(c)
			c.Abort()
			return
		}
		c.Set(contextKeyUserID, claims.UserID)
		c.Set("email", claims.Email)
		c.Next()
	}
}
