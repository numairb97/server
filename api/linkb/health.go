package linkb

import (
	"time"

	"github.com/gin-gonic/gin"
)

var serverStartTime = time.Now()

type HealthHandler struct{}

func NewHealthHandler() *HealthHandler {
	return &HealthHandler{}
}

func (h *HealthHandler) GetHealth(ctx *gin.Context) {
	uptime := time.Since(serverStartTime).Seconds()

	ctx.JSON(200, HealthResponse{
		Status:        "ok",
		UptimeSeconds: int64(uptime),
	})
}
