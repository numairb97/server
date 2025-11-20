package auth

import (
	"crypto/rand"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gotify/server/v2/model"
)

const (
	bAPIKeyHeader = "B-Api-Key"
)

func (a *Auth) RequireBAPIKey() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		apiKey := ctx.Request.Header.Get(bAPIKeyHeader)

		if apiKey == "" {
			ctx.JSON(401, model.BErrorResponse{
				Error: model.BError{
					Type:    "auth.invalid",
					Message: "B-Api-Key header is required",
				},
			})
			ctx.Abort()
			return
		}

		app, err := a.DB.GetApplicationByToken(apiKey)
		if err != nil {
			ctx.JSON(500, model.BErrorResponse{
				Error: model.BError{
					Type:    "internal",
					Message: "an error occurred while authenticating",
				},
			})
			ctx.Abort()
			return
		}

		if app != nil {
			now := time.Now()
			if app.LastUsed == nil || app.LastUsed.Add(5*time.Minute).Before(now) {
				if err := a.DB.UpdateApplicationTokenLastUsed(apiKey, &now); err != nil {
					ctx.JSON(500, model.BErrorResponse{
						Error: model.BError{
							Type:    "internal",
							Message: "an error occurred while authenticating",
						},
					})
					ctx.Abort()
					return
				}
			}
			RegisterAuthentication(ctx, nil, app.UserID, apiKey)
			ctx.Next()
			return
		}

		ctx.JSON(401, model.BErrorResponse{
			Error: model.BError{
				Type:    "auth.invalid",
				Message: "invalid B-Api-Key",
			},
		})
		ctx.Abort()
	}
}

func BRequestIDMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		requestID := generateUUID()
		ctx.Header("B-Request-Id", requestID)
		ctx.Next()
	}
}

func generateUUID() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		now := time.Now().UnixNano()
		for i := 0; i < 16; i++ {
			b[i] = byte(now >> (i * 8))
		}
	}

	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		b[0], b[1], b[2], b[3],
		b[4], b[5],
		b[6], b[7],
		b[8], b[9],
		b[10], b[11], b[12], b[13], b[14], b[15])
}
