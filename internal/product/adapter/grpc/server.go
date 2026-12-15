// Package grpc implements the inbound gRPC adapter for the product
// service: protobuf ↔ domain translation and error mapping.
package grpc

import (
	"context"
	"errors"

	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	"github.com/safyan-dev/order-management-microservice/internal/product/domain"
	"github.com/safyan-dev/order-management-microservice/internal/product/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements product.v1.ProductServiceServer.
type Server struct {
	productv1.UnimplementedProductServiceServer
	uc *usecase.UseCase
}

// NewServer constructs the gRPC adapter around the application layer.
func NewServer(uc *usecase.UseCase) *Server {
	return &Server{uc: uc}
}

func (s *Server) CreateProduct(ctx context.Context, req *productv1.CreateProductRequest) (*productv1.CreateProductResponse, error) {
	id, err := s.uc.Create(ctx, req.GetName(), req.GetPriceCents(), req.GetStockQty())
	if err != nil {
		return nil, toStatus(err)
	}
	return &productv1.CreateProductResponse{Id: id}, nil
}

func (s *Server) ListProducts(ctx context.Context, req *productv1.ListProductsRequest) (*productv1.ListProductsResponse, error) {
	products, err := s.uc.List(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &productv1.ListProductsResponse{}
	for _, p := range products {
		out.Products = append(out.Products, &productv1.Product{
			Id:         p.ID,
			Name:       p.Name,
			PriceCents: p.PriceCents,
			StockQty:   p.StockQty,
		})
	}
	return out, nil
}

func (s *Server) GetProduct(ctx context.Context, req *productv1.GetProductRequest) (*productv1.GetProductResponse, error) {
	p, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &productv1.GetProductResponse{Product: &productv1.Product{
		Id:         p.ID,
		Name:       p.Name,
		PriceCents: p.PriceCents,
		StockQty:   p.StockQty,
	}}, nil
}

func (s *Server) ReserveStock(ctx context.Context, req *productv1.ReserveStockRequest) (*productv1.ReserveStockResponse, error) {
	items := make([]domain.OrderItem, len(req.GetItems()))
	for i, it := range req.GetItems() {
		items[i] = domain.OrderItem{ProductID: it.GetProductId(), Quantity: it.GetQuantity()}
	}
	reserved, err := s.uc.Reserve(ctx, items)
	if err != nil {
		return nil, toStatus(err)
	}
	out := &productv1.ReserveStockResponse{}
	for _, r := range reserved {
		out.Reserved = append(out.Reserved, &productv1.ReservedItem{
			ProductId:      r.ProductID,
			ProductName:    r.ProductName,
			UnitPriceCents: r.UnitPriceCents,
		})
	}
	return out, nil
}

// toStatus maps domain errors to gRPC codes. Unrecognized errors become
// Internal without leaking implementation detail across the wire.
func toStatus(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidName),
		errors.Is(err, domain.ErrInvalidPrice),
		errors.Is(err, domain.ErrInvalidStock),
		errors.Is(err, domain.ErrInvalidReservation):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrProductNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrInsufficientStock):
		return status.Error(codes.ResourceExhausted, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
