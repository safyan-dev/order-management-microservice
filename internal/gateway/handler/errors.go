// Package handler implements the gateway's HTTP handlers. Each handler
// binds JSON, calls a backend service over gRPC, and maps the outcome to
// an HTTP response with a uniform error shape.
package handler

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// errorBody is the uniform error envelope every failed response carries.
type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// respondError writes the envelope with an HTTP status derived from the
// gRPC status code. Keeping one mapping function in one place guarantees
// consistent error responses across all endpoints.
func respondError(c *gin.Context, err error, log *slog.Logger) {
	code, httpStatus := toHTTP(err)
	log.Warn("request failed", "path", c.FullPath(), "code", code, "error", err)

	c.Header("Content-Type", "application/json")
	c.JSON(httpStatus, gin.H{"error": gin.H{
		"code":    code,
		"message": publicMessage(err, httpStatus),
	}})
}

// toHTTP maps gRPC status codes to HTTP codes.
func toHTTP(err error) (string, int) {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return "invalid_request", http.StatusBadRequest
	case codes.NotFound:
		return "not_found", http.StatusNotFound
	case codes.AlreadyExists:
		return "already_exists", http.StatusConflict
	case codes.Unauthenticated:
		return "unauthenticated", http.StatusUnauthorized
	case codes.PermissionDenied:
		return "forbidden", http.StatusForbidden
	case codes.ResourceExhausted:
		return "insufficient_stock", http.StatusBadRequest
	case codes.FailedPrecondition:
		return "precondition_failed", http.StatusBadRequest
	case codes.Unavailable, codes.DeadlineExceeded:
		return "service_unavailable", http.StatusServiceUnavailable
	default:
		return "internal_error", http.StatusInternalServerError
	}
}

// publicMessage hides internal error text for 5xx responses: internals can
// contain stack hints or SQL fragments that must not reach clients.
func publicMessage(err error, httpStatus int) string {
	if httpStatus >= 500 {
		return "internal server error"
	}
	return status.Convert(err).Message()
}

// bindError converts a JSON binding failure into the uniform 400 shape.
func bindError(c *gin.Context, err error) {
	c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{
		"code":    "invalid_request",
		"message": err.Error(),
	}})
}
