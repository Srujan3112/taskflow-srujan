package handlers

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ZapRequestLog emits one structured log line per HTTP request (method + path).
func ZapRequestLog(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		log.Info("http",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
		)
		c.Next()
	}
}
