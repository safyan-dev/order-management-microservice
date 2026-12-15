package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// Logging writes one structured line per request with the fields an
// operator needs to reconstruct traffic: method, path, status, duration.
func Logging(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		log.Info("http request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}
}

// Recovery converts panics into 500 responses so a handler bug cannot take
// the process down. (Gin's built-in Recovery writes to stderr instead of
// slog; this version keeps all logging structured and in one format.)
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered", "error", r, "path", c.Request.URL.Path)
				c.AbortWithStatusJSON(500, gin.H{"error": gin.H{
					"code": "internal_error", "message": "internal server error",
				}})
			}
		}()
		c.Next()
	}
}
