// Package middleware contains the gateway's Gin middlewares: request
// logging, JWT authentication and CORS.
package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/safyan-dev/order-management-microservice/pkg/auth"
)

// CtxUserID is the gin.Context key under which the authenticated user's id
// is stored after the JWT middleware validates a token.
const CtxUserID = "user_id"

// JWT validates the Authorization: Bearer <token> header and, on success,
// stores the token's user id in the request context. The handlers
// downstream read it with CurrentUserID — they never trust any user id
// that arrived in a request body.
func JWT(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || token == "" {
			c.AbortWithStatusJSON(401, gin.H{"error": gin.H{
				"code": "unauthenticated", "message": "missing bearer token",
			}})
			return
		}

		claims, err := auth.VerifyToken(secret, token)
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": gin.H{
				"code": "unauthenticated", "message": "invalid or expired token",
			}})
			return
		}

		c.Set(CtxUserID, claims.UserID)
		c.Next()
	}
}

// CurrentUserID returns the authenticated user id from the context. It is
// only callable inside a handler chain protected by JWT; panicking on
// misuse is deliberate, because a missing value would be a programming
// error, not a runtime condition.
func CurrentUserID(c *gin.Context) string {
	v, ok := c.Get(CtxUserID)
	if !ok {
		panic("CurrentUserID used outside the JWT middleware")
	}
	return v.(string)
}
