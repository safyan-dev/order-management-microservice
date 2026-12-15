// Package grpc holds both gRPC edges of the order service: the inbound
// server (gateway calls in) and the outbound clients (calls to the user
// and product services). Each edge translates protobuf ↔ domain and maps
// status codes ↔ domain errors in exactly one place.
package grpc

import (
	"context"
	"errors"

	orderv1 "github.com/safyan-dev/order-management-microservice/gen/order/v1"
	"github.com/safyan-dev/order-management-microservice/internal/order/domain"
	"github.com/safyan-dev/order-management-microservice/internal/order/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Server implements order.v1.OrderServiceServer.
type Server struct {
	orderv1.UnimplementedOrderServiceServer
	uc *usecase.UseCase
}

// NewServer constructs the inbound gRPC adapter.
func NewServer(uc *usecase.UseCase) *Server {
	return &Server{uc: uc}
}

func (s *Server) CreateOrder(ctx context.Context, req *orderv1.CreateOrderRequest) (*orderv1.CreateOrderResponse, error) {
	items := make([]domain.ReserveItem, len(req.GetItems()))
	for i, it := range req.GetItems() {
		items[i] = domain.ReserveItem{ProductID: it.GetProductId(), Quantity: it.GetQuantity()}
	}

	order, err := s.uc.CreateOrder(ctx, req.GetUserId(), items)
	if err != nil {
		return nil, toStatus(err)
	}
	return &orderv1.CreateOrderResponse{Order: toProtoOrder(order)}, nil
}

func (s *Server) GetOrder(ctx context.Context, req *orderv1.GetOrderRequest) (*orderv1.GetOrderResponse, error) {
	order, err := s.uc.GetOrder(ctx, req.GetId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &orderv1.GetOrderResponse{Order: toProtoOrder(order)}, nil
}

func (s *Server) ListOrdersByUser(ctx context.Context, req *orderv1.ListOrdersByUserRequest) (*orderv1.ListOrdersByUserResponse, error) {
	orders, err := s.uc.ListOrdersByUser(ctx, req.GetUserId())
	if err != nil {
		return nil, toStatus(err)
	}
	out := &orderv1.ListOrdersByUserResponse{}
	for _, o := range orders {
		out.Orders = append(out.Orders, toProtoOrder(&o))
	}
	return out, nil
}

// toProtoOrder converts a domain order to its protobuf representation.
func toProtoOrder(o *domain.Order) *orderv1.Order {
	items := make([]*orderv1.OrderItem, len(o.Items))
	for i, it := range o.Items {
		items[i] = &orderv1.OrderItem{
			ProductId:      it.ProductID,
			ProductName:    it.ProductName,
			Quantity:       it.Quantity,
			UnitPriceCents: it.UnitPriceCents,
		}
	}
	return &orderv1.Order{
		Id:         o.ID,
		UserId:     o.UserID,
		Items:      items,
		TotalCents: o.TotalCents,
		Status:     o.Status,
		CreatedAt:  timestamppb.New(o.CreatedAt),
	}
}

// toStatus maps domain errors to gRPC codes for the inbound edge.
func toStatus(err error) error {
	switch {
	case errors.Is(err, domain.ErrEmptyOrder),
		errors.Is(err, domain.ErrInvalidQuantity),
		errors.Is(err, domain.ErrInvalidPrice):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrUserNotFound),
		errors.Is(err, domain.ErrProductNotFound):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domain.ErrInsufficientStock):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, domain.ErrOrderNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
