package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
)

// ProductHandler exposes the catalog. Reading is public (browsing does not
// require an account); creating products is authenticated.
type ProductHandler struct {
	product productv1.ProductServiceClient
	log     *slog.Logger
}

// NewProductHandler constructs the product endpoints.
func NewProductHandler(product productv1.ProductServiceClient, log *slog.Logger) *ProductHandler {
	return &ProductHandler{product: product, log: log}
}

type createProductRequest struct {
	Name       string `json:"name" binding:"required"`
	PriceCents int64  `json:"price_cents" binding:"required,min=0"`
	StockQty   int32  `json:"stock_qty" binding:"required,min=0"`
}

// Create adds a catalog product. Idempotency and role checks (who may
// create products) are out of scope by design; see README future work.
func (h *ProductHandler) Create(c *gin.Context) {
	var req createProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		bindError(c, err)
		return
	}

	resp, err := h.product.CreateProduct(c.Request.Context(), &productv1.CreateProductRequest{
		Name:       req.Name,
		PriceCents: req.PriceCents,
		StockQty:   req.StockQty,
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"product_id": resp.GetId()})
}

// List returns the whole catalog.
func (h *ProductHandler) List(c *gin.Context) {
	resp, err := h.product.ListProducts(c.Request.Context(), &productv1.ListProductsRequest{})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	out := make([]gin.H, 0, len(resp.GetProducts()))
	for _, p := range resp.GetProducts() {
		out = append(out, gin.H{
			"id":          p.GetId(),
			"name":        p.GetName(),
			"price_cents": p.GetPriceCents(),
			"stock_qty":   p.GetStockQty(),
		})
	}
	c.JSON(http.StatusOK, gin.H{"products": out})
}

// Get returns one product; a missing id maps to 404.
func (h *ProductHandler) Get(c *gin.Context) {
	resp, err := h.product.GetProduct(c.Request.Context(), &productv1.GetProductRequest{
		Id: c.Param("id"),
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	p := resp.GetProduct()
	c.JSON(http.StatusOK, gin.H{
		"product": gin.H{
			"id":          p.GetId(),
			"name":        p.GetName(),
			"price_cents": p.GetPriceCents(),
			"stock_qty":   p.GetStockQty(),
		},
	})
}
