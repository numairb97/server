package linkb

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gotify/server/v2/auth"
	"github.com/gotify/server/v2/model"
)

type Database interface {
	GetApplicationByToken(token string) (*model.Application, error)
	UpdateApplicationTokenLastUsed(token string, t *time.Time) error
}

func BRequestID() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		requestID := uuid.New().String()
		ctx.Set("b-request-id", requestID)
		ctx.Header("B-Request-Id", requestID)
		ctx.Next()
	}
}

func LinkBAuth(db Database) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		apiKey := ctx.Request.Header.Get("B-Api-Key")

		if apiKey == "" {
			AuthInvalid(ctx)
			ctx.Abort()
			return
		}

		app, err := db.GetApplicationByToken(apiKey)
		if err != nil {
			InternalError(ctx, "Error authenticating request")
			ctx.Abort()
			return
		}

		if app == nil {
			AuthInvalid(ctx)
			ctx.Abort()
			return
		}

		now := time.Now()
		if app.LastUsed == nil || app.LastUsed.Add(5*time.Minute).Before(now) {
			if err := db.UpdateApplicationTokenLastUsed(apiKey, &now); err != nil {
				InternalError(ctx, "Error updating token usage")
				ctx.Abort()
				return
			}
		}

		auth.RegisterAuthentication(ctx, nil, app.UserID, apiKey)
		ctx.Set("linkb-app-id", app.ID)
		ctx.Next()
	}
}

func GetRequestID(ctx *gin.Context) string {
	if requestID, exists := ctx.Get("b-request-id"); exists {
		if id, ok := requestID.(string); ok {
			return id
		}
	}
	return ""
}

func GetAppID(ctx *gin.Context) uint {
	if appID, exists := ctx.Get("linkb-app-id"); exists {
		if id, ok := appID.(uint); ok {
			return id
		}
	}
	return 0
}
