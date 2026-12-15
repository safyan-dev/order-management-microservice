// Package gateway contains the HTTP edge of the system: a Gin application
// that terminates all public REST traffic, validates JWT sessions, and
// forwards calls to the backing services over gRPC. It owns no data — the
// gateway is stateless by design, which is what makes it horizontally
// scalable.
package gateway

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	orderv1 "github.com/safyan-dev/order-management-microservice/gen/order/v1"
	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	"github.com/safyan-dev/order-management-microservice/internal/gateway/handler"
	"github.com/safyan-dev/order-management-microservice/internal/gateway/middleware"
)

// NewRouter builds the complete Gin engine. Versioned route groups keep
// `/api/v1` in one place; if a v2 ever needs different contracts, a second
// group can live next to it without disturbing v1.
func NewRouter(jwtSecret string, user userv1.UserServiceClient, product productv1.ProductServiceClient, order orderv1.OrderServiceClient, log *slog.Logger) *gin.Engine {
	r := gin.New()
	r.Use(
		middleware.Recovery(log),
		middleware.Logging(log),
		middleware.CORS(),
	)

	auth := handler.NewAuthHandler(user, log)
	products := handler.NewProductHandler(product, log)
	orders := handler.NewOrderHandler(order, log)

	v1 := r.Group("/api/v1")

	// Authentication endpoints are public: they establish identity.
	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/register", auth.Register)
		authGroup.POST("/login", auth.Login)
	}

	// Everything below requires a valid session token.
	protected := v1.Group("", middleware.JWT(jwtSecret))
	{
		// /users/me resolves identity from the token.
		protected.GET("/users/me", auth.Me)

		// Catalog: browsing is read-only and could be public, but keeping
		// writes and reads under one group documents the intent clearly.
		productGroup := protected.Group("/products")
		{
			productGroup.POST("", products.Create)
			productGroup.GET("", products.List)
			productGroup.GET("/:id", products.Get)
		}

		// Orders: create, read one, and list the caller's own history.
		orderGroup := protected.Group("/orders")
		{
			orderGroup.POST("", orders.Create)
			orderGroup.GET("/:id", orders.Get)
		}
		protected.GET("/users/me/orders", orders.ListMine)
	}

	// Liveness probe: 200 as soon as the process is up.
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	return r
}
