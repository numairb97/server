package linkb

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func respondWithError(ctx *gin.Context, statusCode int, errorType, message string, details map[string]string) {
	ctx.JSON(statusCode, ErrorResponse{
		Error: ErrorDetail{
			Type:    errorType,
			Message: message,
			Details: details,
		},
	})
}

func AuthInvalid(ctx *gin.Context) {
	respondWithError(ctx, http.StatusUnauthorized, "auth.invalid", "Invalid or missing B-Api-Key", nil)
}

func MsgInvalid(ctx *gin.Context, message string, details map[string]string) {
	respondWithError(ctx, http.StatusBadRequest, "msg.invalid", message, details)
}

func MsgDuplicate(ctx *gin.Context) {
	respondWithError(ctx, http.StatusConflict, "msg.duplicate", "Duplicate message detected without dedupe_key", nil)
}

func UpstreamError(ctx *gin.Context, err error) {
	message := "Upstream error occurred"
	if err != nil {
		message = err.Error()
	}
	respondWithError(ctx, http.StatusBadGateway, "upstream.error", message, nil)
}

func UpstreamTimeout(ctx *gin.Context) {
	respondWithError(ctx, http.StatusGatewayTimeout, "upstream.timeout", "Upstream request timed out", nil)
}

func InternalError(ctx *gin.Context, message string) {
	if message == "" {
		message = "Internal server error"
	}
	respondWithError(ctx, http.StatusInternalServerError, "internal", message, nil)
}

func NotFound(ctx *gin.Context) {
	respondWithError(ctx, http.StatusNotFound, "msg.not_found", "Message not found", nil)
}
