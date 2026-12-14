// Package grpc implements the inbound gRPC adapter for the user service.
// It translates protobuf messages to domain entities, calls the usecase,
// and maps domain errors to gRPC status codes — the only place where those
// two worlds meet.
package grpc

import (
	"context"
	"errors"

	"github.com/safyan-dev/order-management-microservice/gen/user/v1"
	"github.com/safyan-dev/order-management-microservice/internal/user/domain"
	"github.com/safyan-dev/order-management-microservice/internal/user/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements user.v1.UserServiceServer.
type Server struct {
	userv1.UnimplementedUserServiceServer
	uc *usecase.UseCase
}

// NewServer constructs the gRPC adapter around the application layer.
func NewServer(uc *usecase.UseCase) *Server {
	return &Server{uc: uc}
}

func (s *Server) Register(ctx context.Context, req *userv1.RegisterRequest) (*userv1.RegisterResponse, error) {
	id, err := s.uc.Register(ctx, req.GetEmail(), req.GetPassword(), req.GetName())
	if err != nil {
		return nil, toStatus(err)
	}
	return &userv1.RegisterResponse{UserId: id}, nil
}

func (s *Server) Login(ctx context.Context, req *userv1.LoginRequest) (*userv1.LoginResponse, error) {
	token, userID, err := s.uc.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, toStatus(err)
	}
	return &userv1.LoginResponse{Token: token, UserId: userID}, nil
}

func (s *Server) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	u, err := s.uc.GetUser(ctx, req.GetUserId())
	if err != nil {
		return nil, toStatus(err)
	}
	return &userv1.GetUserResponse{
		UserId: u.ID,
		Email:  u.Email,
		Name:   u.Name,
	}, nil
}

// toStatus maps domain errors to gRPC codes. Anything unexpected becomes
// an Internal error with no detail leak — internal messages could contain
// SQL text or stack hints that should not cross the network boundary.
func toStatus(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidEmail),
		errors.Is(err, domain.ErrInvalidName),
		errors.Is(err, domain.ErrPasswordTooShort):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrEmailTaken):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrInvalidCredentials):
		return status.Error(codes.Unauthenticated, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
