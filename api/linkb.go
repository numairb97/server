package api

import (
	"crypto/rand"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gotify/server/v2/auth"
	"github.com/gotify/server/v2/model"
)

type LinkBDatabase interface {
	GetApplicationByToken(token string) (*model.Application, error)
	CreateMessage(message *model.Message) error
	GetMessageByID(id uint) (*model.Message, error)
	CreateBMessage(bmsg *model.BMessage) error
	GetBMessageByID(id string) (*model.BMessage, error)
	GetBMessageByDedupeKey(userID uint, topic, dedupeKey string) (*model.BMessage, error)
}

type LinkBAPI struct {
	DB        LinkBDatabase
	Notifier  Notifier
	StartTime time.Time
}

var topicPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func (a *LinkBAPI) CreateBMessage(ctx *gin.Context) {
	var req model.BMessageCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "invalid request body",
				Details: map[string]interface{}{"error": err.Error()},
			},
		})
		return
	}

	if len(req.Topic) < 1 || len(req.Topic) > 200 {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "topic must be between 1 and 200 characters",
				Details: map[string]interface{}{"field": "topic"},
			},
		})
		return
	}
	if !topicPattern.MatchString(req.Topic) {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "topic must contain only URL-safe characters (A-Za-z0-9._-)",
				Details: map[string]interface{}{"field": "topic"},
			},
		})
		return
	}

	if strings.TrimSpace(req.Payload.Body) == "" {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "payload.body is required",
				Details: map[string]interface{}{"field": "payload.body"},
			},
		})
		return
	}
	if len(req.Payload.Body) > 20000 {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "payload.body must not exceed 20000 characters",
				Details: map[string]interface{}{"field": "payload.body"},
			},
		})
		return
	}

	if len(req.Payload.Headline) > 200 {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "payload.headline must not exceed 200 characters",
				Details: map[string]interface{}{"field": "payload.headline"},
			},
		})
		return
	}

	if req.Payload.Urgency < -2 || req.Payload.Urgency > 10 {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "payload.urgency must be between -2 and 10",
				Details: map[string]interface{}{"field": "payload.urgency"},
			},
		})
		return
	}

	if len(req.DedupeKey) > 200 {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "dedupe_key must not exceed 200 characters",
				Details: map[string]interface{}{"field": "dedupe_key"},
			},
		})
		return
	}

	if req.Delivery != nil && (req.Delivery.TTLSeconds < 0 || req.Delivery.TTLSeconds > 604800) {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "delivery.ttl_seconds must be between 0 and 604800",
				Details: map[string]interface{}{"field": "delivery.ttl_seconds"},
			},
		})
		return
	}

	userID := auth.GetUserID(ctx)
	tokenID := auth.GetTokenID(ctx)

	if req.DedupeKey != "" {
		existing, err := a.DB.GetBMessageByDedupeKey(userID, req.Topic, req.DedupeKey)
		if err == nil && existing != nil {
			upstreamMsg, err := a.DB.GetMessageByID(existing.UpstreamMessageID)
			if err == nil && upstreamMsg != nil {
				response := a.buildBMessageResponse(existing, upstreamMsg)
				ctx.JSON(200, response)
				return
			}
		}
	}

	app, err := a.DB.GetApplicationByToken(tokenID)
	if err != nil {
		ctx.JSON(502, model.BErrorResponse{
			Error: model.BError{
				Type:    "upstream.error",
				Message: "failed to get application",
			},
		})
		return
	}
	if app == nil {
		ctx.JSON(401, model.BErrorResponse{
			Error: model.BError{
				Type:    "auth.invalid",
				Message: "invalid application token",
			},
		})
		return
	}

	gotifyMsg := &model.Message{
		ApplicationID: app.ID,
		Title:         req.Payload.Headline,
		Message:       req.Payload.Body,
		Priority:      a.mapUrgencyToPriority(req.Payload.Urgency),
		Date:          time.Now(),
	}

	if strings.TrimSpace(gotifyMsg.Title) == "" {
		gotifyMsg.Title = app.Name
	}

	if req.Payload.Meta != nil && len(req.Payload.Meta) > 0 {
		extrasJSON, err := json.Marshal(req.Payload.Meta)
		if err == nil {
			gotifyMsg.Extras = extrasJSON
		}
	}

	if err := a.DB.CreateMessage(gotifyMsg); err != nil {
		ctx.JSON(502, model.BErrorResponse{
			Error: model.BError{
				Type:    "upstream.error",
				Message: "failed to create upstream message",
			},
		})
		return
	}

	a.Notifier.Notify(userID, toExternalMessage(gotifyMsg))

	bmsgID := generateBMessageID()
	var expiresAt *time.Time
	if req.Delivery != nil && req.Delivery.TTLSeconds > 0 {
		expiry := time.Now().Add(time.Duration(req.Delivery.TTLSeconds) * time.Second)
		expiresAt = &expiry
	}

	bmsg := &model.BMessage{
		ID:                bmsgID,
		Topic:             req.Topic,
		DedupeKey:         req.DedupeKey,
		UpstreamMessageID: gotifyMsg.ID,
		UserID:            userID,
		CreatedAt:         gotifyMsg.Date,
		ExpiresAt:         expiresAt,
	}

	if err := a.DB.CreateBMessage(bmsg); err != nil {
		ctx.JSON(500, model.BErrorResponse{
			Error: model.BError{
				Type:    "internal",
				Message: "failed to create Link-B message record",
			},
		})
		return
	}

	response := a.buildBMessageResponse(bmsg, gotifyMsg)
	ctx.JSON(201, response)
}

func (a *LinkBAPI) GetBMessage(ctx *gin.Context) {
	id := ctx.Param("id")
	if id == "" {
		ctx.JSON(400, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "message id is required",
			},
		})
		return
	}

	bmsg, err := a.DB.GetBMessageByID(id)
	if err != nil {
		ctx.JSON(500, model.BErrorResponse{
			Error: model.BError{
				Type:    "internal",
				Message: "failed to retrieve message",
			},
		})
		return
	}

	if bmsg == nil {
		ctx.JSON(404, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "message not found",
			},
		})
		return
	}

	userID := auth.GetUserID(ctx)
	if bmsg.UserID != userID {
		ctx.JSON(404, model.BErrorResponse{
			Error: model.BError{
				Type:    "msg.invalid",
				Message: "message not found",
			},
		})
		return
	}

	upstreamMsg, err := a.DB.GetMessageByID(bmsg.UpstreamMessageID)
	if err != nil || upstreamMsg == nil {
		ctx.JSON(500, model.BErrorResponse{
			Error: model.BError{
				Type:    "internal",
				Message: "failed to retrieve upstream message",
			},
		})
		return
	}

	response := a.buildBMessageResponse(bmsg, upstreamMsg)
	ctx.JSON(200, response)
}

func (a *LinkBAPI) GetBHealth(ctx *gin.Context) {
	uptime := int64(time.Since(a.StartTime).Seconds())
	ctx.JSON(200, model.BHealthResponse{
		Status:        "ok",
		UptimeSeconds: uptime,
	})
}

func (a *LinkBAPI) buildBMessageResponse(bmsg *model.BMessage, upstreamMsg *model.Message) model.BMessageResponse {
	response := model.BMessageResponse{
		ID:        bmsg.ID,
		Topic:     bmsg.Topic,
		Headline:  upstreamMsg.Title,
		Body:      upstreamMsg.Message,
		Urgency:   a.mapPriorityToUrgency(upstreamMsg.Priority),
		CreatedAt: bmsg.CreatedAt,
		Upstream: model.BMessageUpstream{
			MessageID: upstreamMsg.ID,
		},
	}

	if len(upstreamMsg.Extras) > 0 {
		var meta map[string]interface{}
		if err := json.Unmarshal(upstreamMsg.Extras, &meta); err == nil {
			response.Meta = meta
		}
	}

	return response
}

func (a *LinkBAPI) mapUrgencyToPriority(urgency int) int {
	if urgency < 0 {
		return 0
	}
	if urgency > 10 {
		return 10
	}
	return urgency
}

func (a *LinkBAPI) mapPriorityToUrgency(priority int) int {
	return priority
}

func generateBMessageID() string {
	timestamp := time.Now().UnixMilli()
	randomBytes := make([]byte, 10)
	rand.Read(randomBytes)

	encoded := encodeBase32(timestamp, randomBytes)
	return "bmsg_" + encoded
}

func encodeBase32(timestamp int64, randomBytes []byte) string {
	const base32Chars = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

	result := make([]byte, 26)
	ts := uint64(timestamp)
	for i := 9; i >= 0; i-- {
		result[i] = base32Chars[ts&0x1F]
		ts >>= 5
	}

	for i := 0; i < 10; i++ {
		if i < len(randomBytes) {
			result[10+i] = base32Chars[randomBytes[i]&0x1F]
		} else {
			result[10+i] = base32Chars[0]
		}
	}

	return string(result)
}
