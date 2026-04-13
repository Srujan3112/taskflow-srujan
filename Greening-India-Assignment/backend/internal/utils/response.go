package utils

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func ValidationError(c *gin.Context, fields map[string]string) {
	c.JSON(http.StatusBadRequest, gin.H{
		"error":  "validation failed",
		"fields": fields,
	})
}

func JSONError(c *gin.Context, code int, msg string) {
	c.JSON(code, gin.H{"error": msg})
}

func NotFound(c *gin.Context) {
	JSONError(c, http.StatusNotFound, "not found")
}

func Forbidden(c *gin.Context) {
	JSONError(c, http.StatusForbidden, "forbidden")
}

func Unauthorized(c *gin.Context) {
	JSONError(c, http.StatusUnauthorized, "unauthorized")
}
