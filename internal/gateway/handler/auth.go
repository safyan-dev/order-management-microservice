package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	userv1 "github.com/safyan-dev/order-management-microservice/gen/user/v1"
	"github.com/safyan-dev/order-management-microservice/internal/gateway/middleware"
)

// AuthHandler exposes registration and login. It is the only place that
// sees plaintext passwords on the wire path — forwarding straight to the
// user service over gRPC, which hashes before storing.
type AuthHandler struct {
	user userv1.UserServiceClient
	log  *slog.Logger
}

// NewAuthHandler constructs the auth endpoints.
func NewAuthHandler(user userv1.UserServiceClient, log *slog.Logger) *AuthHandler {
	return &AuthHandler{user: user, log: log}
}

type registerRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
	Name     string `json:"name" binding:"required"`
}

// Register creates an account and returns its id.
func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		bindError(c, err)
		return
	}

	resp, err := h.user.Register(c.Request.Context(), &userv1.RegisterRequest{
		Email:    req.Email,
		Password: req.Password,
		Name:     req.Name,
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user_id": resp.GetUserId()})
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// Login exchanges credentials for a session token. Bad credentials are
// 401; unknown emails and wrong passwords are indistinguishable by design.
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		bindError(c, err)
		return
	}

	resp, err := h.user.Login(c.Request.Context(), &userv1.LoginRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": resp.GetToken(), "user_id": resp.GetUserId()})
}

// Me returns the authenticated user's profile; the id comes from the JWT,
// never from a query parameter.
func (h *AuthHandler) Me(c *gin.Context) {
	resp, err := h.user.GetUser(c.Request.Context(), &userv1.GetUserRequest{
		UserId: CurrentUserID(c),
	})
	if err != nil {
		respondError(c, err, h.log)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"user_id": resp.GetUserId(),
		"email":   resp.GetEmail(),
		"name":    resp.GetName(),
	})
}

// CurrentUserID reads the authenticated user id set by the JWT middleware.
func CurrentUserID(c *gin.Context) string {
	return c.GetString(middleware.CtxUserID)
}
