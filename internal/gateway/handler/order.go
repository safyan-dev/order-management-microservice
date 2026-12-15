package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	orderv1 "github.com/safyan-dev/order-management-microservice/gen/order/v1"
)

// OrderHandler exposes order operations. The user id always comes from the
// JWT context — a client cannot create or read orders on behalf of
// someone else by supplying a different id.
type OrderHandler struct {
	order orderv1.OrderServiceClient
	log   *slog.Logger
}

// NewOrderHandler constructs the order endpoints.
func NewOrderHandler(order orderv1.OrderServiceClient, log *slog.Logger) *OrderHandler {
	return &OrderHandler{order: order, log: log}
}

type orderItemRequest struct {
	ProductID string `json:"product_id" binding:"required"`
	Quantity  int32  `json:"quantity" binding:"required,min=1"`
}

type createOrderRequest struct {
	Items []orderItemRequest `json:"items" binding:"required,min=1"`
}

// Create places an order. Note there is no user_id in the request body:
// the order service receives the authenticated identity.
func (h *OrderHandler) Create(c *gin.Context) {
	var req createOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		bindError(c, err)
		return
	}

	items := make([]*orderv1.OrderItem, len(req.Items))
	for i, it := range req.Items {
		items[i] = &orderv1.OrderItem{ProductId: it.ProductID, Quantity: it.Quantity}
	}

	resp, err := h.order.CreateOrder(c.Request.Context(), &orderv1.CreateOrderRequest{
		UserId: CurrentUserID(c),
		Items:  items,
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"order": orderJSON(resp.GetOrder())})
}

// Get returns one order by id.
func (h *OrderHandler) Get(c *gin.Context) {
	resp, err := h.order.GetOrder(c.Request.Context(), &orderv1.GetOrderRequest{
		Id: c.Param("id"),
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	c.JSON(http.StatusOK, gin.H{"order": orderJSON(resp.GetOrder())})
}

// ListMine returns the authenticated user's orders.
func (h *OrderHandler) ListMine(c *gin.Context) {
	resp, err := h.order.ListOrdersByUser(c.Request.Context(), &orderv1.ListOrdersByUserRequest{
		UserId: CurrentUserID(c),
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	out := make([]gin.H, 0, len(resp.GetOrders()))
	for _, o := range resp.GetOrders() {
		out = append(out, orderJSON(o))
	}
	c.JSON(http.StatusOK, gin.H{"orders": out})
}

// orderJSON shapes an order for HTTP responses.
func orderJSON(o *orderv1.Order) gin.H {
	items := make([]gin.H, len(o.GetItems()))
	for i, it := range o.GetItems() {
		items[i] = gin.H{
			"product_id":       it.GetProductId(),
			"product_name":     it.GetProductName(),
			"quantity":         it.GetQuantity(),
			"unit_price_cents": it.GetUnitPriceCents(),
		}
	}
	return gin.H{
		"id":          o.GetId(),
		"user_id":     o.GetUserId(),
		"items":       items,
		"total_cents": o.GetTotalCents(),
		"status":      o.GetStatus(),
		"created_at":  o.GetCreatedAt().AsTime().Format("2006-01-02T15:04:05Z07:00"),
	}
}
