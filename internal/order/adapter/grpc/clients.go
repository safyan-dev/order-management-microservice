package grpc

import (
	"context"
	"errors"

	productv1 "github.com/safyan-dev/order-management-microservice/gen/product/v1"
	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	"github.com/safyan-dev/order-management-microservice/internal/order/domain"
	"github.com/safyan-dev/order-management-microservice/internal/order/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// UserClient adapts the generated user-service client to the usecase's
// UserClient port. This is where remote failures become domain errors:
// the usecase never imports grpc/status itself.
type UserClient struct {
	client userv1.UserServiceClient
}

// NewUserClient wraps a connected user-service client.
func NewUserClient(client userv1.UserServiceClient) *UserClient {
	return &UserClient{client: client}
}

// GetUser verifies the user exists; a remote NotFound becomes
// domain.ErrUserNotFound, anything else bubbles up as-is.
func (c *UserClient) GetUser(ctx context.Context, userID string) (*usecase.UserInfo, error) {
	resp, err := c.client.GetUser(ctx, &userv1.GetUserRequest{UserId: userID})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return &usecase.UserInfo{
		ID:    resp.GetUserId(),
		Email: resp.GetEmail(),
		Name:  resp.GetName(),
	}, nil
}

// ProductClient adapts the generated product-service client to the
// ProductClient port.
type ProductClient struct {
	client productv1.ProductServiceClient
}

// NewProductClient wraps a connected product-service client.
func NewProductClient(client productv1.ProductServiceClient) *ProductClient {
	return &ProductClient{client: client}
}

// ReserveStock calls the product service's atomic reservation and
// translates its outcome: ResourceExhausted → ErrInsufficientStock,
// NotFound → ErrProductNotFound.
func (c *ProductClient) ReserveStock(ctx context.Context, items []domain.ReserveItem) ([]domain.ReservedProduct, error) {
	req := &productv1.ReserveStockRequest{}
	for _, it := range items {
		req.Items = append(req.Items, &productv1.OrderItem{
			ProductId: it.ProductID,
			Quantity:  it.Quantity,
		})
	}

	resp, err := c.client.ReserveStock(ctx, req)
	if err != nil {
		switch status.Code(err) {
		case codes.ResourceExhausted:
			return nil, domain.ErrInsufficientStock
		case codes.NotFound:
			return nil, domain.ErrProductNotFound
		case codes.InvalidArgument:
			return nil, errors.New("product service rejected reservation")
		default:
			return nil, err
		}
	}

	reserved := make([]domain.ReservedProduct, 0, len(resp.GetReserved()))
	for _, r := range resp.GetReserved() {
		reserved = append(reserved, domain.ReservedProduct{
			ProductID:      r.GetProductId(),
			ProductName:    r.GetProductName(),
			UnitPriceCents: r.GetUnitPriceCents(),
		})
	}
	return reserved, nil
}
