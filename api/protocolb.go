package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gotify/server/v2/model"
)

type ProtocolBDatabase interface {
	GetApplicationByToken(token string) (*model.Application, error)
	CreateMessage(message *model.Message) error
	GetMessageByID(id uint) (*model.Message, error)
	CreateProtocolBMessage(pbMsg *model.ProtocolBMessage) error
	GetProtocolBMessageByBMessageID(bmsgID string) (*model.ProtocolBMessage, error)
	GetProtocolBMessageByDedupeKey(userID uint, topic string, dedupeKey string) (*model.ProtocolBMessage, error)
}

type ProtocolBAPI struct {
	DB        ProtocolBDatabase
	Notifier  Notifier
	StartTime time.Time
}

var topicPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func BRequestIDMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		requestID := uuid.New().String()
		ctx.Header("B-Request-Id", requestID)
		ctx.Set("b-request-id", requestID)
		ctx.Next()
	}
}

func (a *ProtocolBAPI) RequireBApiKey() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		apiKey := ctx.GetHeader("B-Api-Key")

		if apiKey == "" {
			respondWithProtocolBError(ctx, 401, "auth.invalid", "Missing B-Api-Key header", nil)
			ctx.Abort()
			return
		}

		if len(apiKey) < 40 {
			respondWithProtocolBError(ctx, 401, "auth.invalid", "Invalid B-Api-Key format", nil)
			ctx.Abort()
			return
		}

		app, err := a.DB.GetApplicationByToken(apiKey)
		if err != nil {
			respondWithProtocolBError(ctx, 500, "internal", "Internal server error", nil)
			ctx.Abort()
			return
		}

		if app == nil {
			respondWithProtocolBError(ctx, 401, "auth.invalid", "Invalid B-Api-Key", nil)
			ctx.Abort()
			return
		}

		ctx.Set("b-user-id", app.UserID)
		ctx.Set("b-app-id", app.ID)
		ctx.Set("b-app-token", apiKey)
		ctx.Next()
	}
}

func (a *ProtocolBAPI) CreateMessage(ctx *gin.Context) {
	var req model.ProtocolBMessageCreate

	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Invalid request body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	if len(req.Topic) < 1 || len(req.Topic) > 200 {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Topic must be 1-200 characters", map[string]interface{}{
			"field": "topic",
		})
		return
	}
	if !topicPattern.MatchString(req.Topic) {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Topic must contain only URL-safe characters (A-Za-z0-9._-)", map[string]interface{}{
			"field": "topic",
		})
		return
	}

	if len(req.Payload.Body) == 0 {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Payload body is required", map[string]interface{}{
			"field": "payload.body",
		})
		return
	}
	if len(req.Payload.Body) > 20000 {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Payload body must not exceed 20000 characters", map[string]interface{}{
			"field": "payload.body",
		})
		return
	}

	if req.Payload.Headline != nil && len(*req.Payload.Headline) > 200 {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Payload headline must not exceed 200 characters", map[string]interface{}{
			"field": "payload.headline",
		})
		return
	}

	urgency := 0
	if req.Payload.Urgency != nil {
		if *req.Payload.Urgency < -2 || *req.Payload.Urgency > 10 {
			respondWithProtocolBError(ctx, 400, "msg.invalid", "Payload urgency must be between -2 and 10", map[string]interface{}{
				"field": "payload.urgency",
			})
			return
		}
		urgency = *req.Payload.Urgency
	}

	if req.DedupeKey != nil && len(*req.DedupeKey) > 200 {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Dedupe key must not exceed 200 characters", map[string]interface{}{
			"field": "dedupe_key",
		})
		return
	}

	ttlSeconds := 0
	if req.Delivery != nil && req.Delivery.TTLSeconds != nil {
		if *req.Delivery.TTLSeconds < 0 || *req.Delivery.TTLSeconds > 604800 {
			respondWithProtocolBError(ctx, 400, "msg.invalid", "TTL seconds must be between 0 and 604800", map[string]interface{}{
				"field": "delivery.ttl_seconds",
			})
			return
		}
		ttlSeconds = *req.Delivery.TTLSeconds
	}

	silent := false
	if req.Delivery != nil && req.Delivery.Silent != nil {
		silent = *req.Delivery.Silent
	}

	if req.Payload.Meta != nil {
		if err := validateMeta(req.Payload.Meta, 0); err != nil {
			respondWithProtocolBError(ctx, 400, "msg.invalid", err.Error(), map[string]interface{}{
				"field": "payload.meta",
			})
			return
		}
	}

	userID := ctx.GetUint("b-user-id")
	appID := ctx.GetUint("b-app-id")

	if req.DedupeKey != nil && *req.DedupeKey != "" {
		existing, err := a.DB.GetProtocolBMessageByDedupeKey(userID, req.Topic, *req.DedupeKey)
		if err != nil {
			respondWithProtocolBError(ctx, 500, "internal", "Internal server error", nil)
			return
		}
		if existing != nil {
			existingMsg, err := a.DB.GetMessageByID(existing.MessageID)
			if err != nil {
				respondWithProtocolBError(ctx, 500, "internal", "Internal server error", nil)
				return
			}
			if existingMsg != nil {
				response := buildProtocolBResponse(existing, existingMsg, ctx.GetString("b-request-id"))
				ctx.JSON(200, response)
				return
			}
		}
	}

	headline := ""
	if req.Payload.Headline != nil {
		headline = *req.Payload.Headline
	}

	internalMsg := &model.Message{
		ApplicationID: appID,
		Message:       req.Payload.Body,
		Title:         headline,
		Priority:      urgency,
		Date:          time.Now(),
	}

	if req.Payload.Meta != nil {
		extras, err := json.Marshal(req.Payload.Meta)
		if err != nil {
			respondWithProtocolBError(ctx, 400, "msg.invalid", "Invalid meta format", map[string]interface{}{
				"field": "payload.meta",
			})
			return
		}
		internalMsg.Extras = extras
	}

	if err := a.DB.CreateMessage(internalMsg); err != nil {
		respondWithProtocolBError(ctx, 502, "upstream.error", "Failed to create message in upstream", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	bmsgID := generateBMessageID()

	dedupeKey := ""
	if req.DedupeKey != nil {
		dedupeKey = *req.DedupeKey
	}

	pbMsg := &model.ProtocolBMessage{
		BMessageID: bmsgID,
		MessageID:  internalMsg.ID,
		Topic:      req.Topic,
		DedupeKey:  dedupeKey,
		UserID:     userID,
		CreatedAt:  internalMsg.Date,
		TTLSeconds: ttlSeconds,
		Silent:     silent,
	}

	if err := a.DB.CreateProtocolBMessage(pbMsg); err != nil {
		respondWithProtocolBError(ctx, 500, "internal", "Internal server error", nil)
		return
	}

	externalMsg := toExternalMessage(internalMsg)
	a.Notifier.Notify(userID, externalMsg)

	response := buildProtocolBResponse(pbMsg, internalMsg, ctx.GetString("b-request-id"))
	ctx.JSON(201, response)
}

func (a *ProtocolBAPI) GetMessage(ctx *gin.Context) {
	bmsgID := ctx.Param("id")

	if bmsgID == "" {
		respondWithProtocolBError(ctx, 400, "msg.invalid", "Message ID is required", nil)
		return
	}

	pbMsg, err := a.DB.GetProtocolBMessageByBMessageID(bmsgID)
	if err != nil {
		respondWithProtocolBError(ctx, 500, "internal", "Internal server error", nil)
		return
	}

	if pbMsg == nil {
		respondWithProtocolBError(ctx, 404, "msg.not_found", "Message not found", nil)
		return
	}

	userID := ctx.GetUint("b-user-id")
	if pbMsg.UserID != userID {
		respondWithProtocolBError(ctx, 404, "msg.not_found", "Message not found", nil)
		return
	}

	internalMsg, err := a.DB.GetMessageByID(pbMsg.MessageID)
	if err != nil {
		respondWithProtocolBError(ctx, 500, "internal", "Internal server error", nil)
		return
	}

	if internalMsg == nil {
		respondWithProtocolBError(ctx, 404, "msg.not_found", "Message not found", nil)
		return
	}

	response := buildProtocolBResponse(pbMsg, internalMsg, ctx.GetString("b-request-id"))
	ctx.JSON(200, response)
}

func (a *ProtocolBAPI) Health(ctx *gin.Context) {
	uptime := int64(time.Since(a.StartTime).Seconds())
	ctx.JSON(200, model.ProtocolBHealth{
		Status:        "ok",
		UptimeSeconds: uptime,
	})
}

func generateBMessageID() string {
	timestamp := time.Now().UnixNano()
	randomBytes := make([]byte, 8)
	rand.Read(randomBytes)

	id := fmt.Sprintf("bmsg_%d%s", timestamp, hex.EncodeToString(randomBytes)[:16])
	return id
}

func buildProtocolBResponse(pbMsg *model.ProtocolBMessage, internalMsg *model.Message, trace string) model.ProtocolBMessageResponse {
	response := model.ProtocolBMessageResponse{
		ID:        pbMsg.BMessageID,
		Topic:     pbMsg.Topic,
		Headline:  internalMsg.Title,
		Body:      internalMsg.Message,
		Urgency:   internalMsg.Priority,
		CreatedAt: pbMsg.CreatedAt.Format(time.RFC3339),
		Upstream: model.ProtocolBUpstream{
			MessageID: internalMsg.ID,
			Trace:     trace,
		},
	}

	if len(internalMsg.Extras) > 0 {
		var meta map[string]interface{}
		if err := json.Unmarshal(internalMsg.Extras, &meta); err == nil {
			response.Meta = meta
		}
	}

	return response
}

func respondWithProtocolBError(ctx *gin.Context, statusCode int, errorType string, message string, details map[string]interface{}) {
	ctx.JSON(statusCode, model.ProtocolBError{
		Error: model.ProtocolBErrorDetail{
			Type:    errorType,
			Message: message,
			Details: details,
		},
	})
}

func validateMeta(meta map[string]interface{}, depth int) error {
	if depth > 4 {
		return fmt.Errorf("meta object depth exceeds maximum of 4")
	}

	for key, value := range meta {
		if len(key) > 50 {
			return fmt.Errorf("meta key '%s' exceeds maximum length of 50 characters", key)
		}

		switch v := value.(type) {
		case map[string]interface{}:
			if err := validateMeta(v, depth+1); err != nil {
				return err
			}
		case []interface{}:
			if err := validateMetaArray(v, depth+1); err != nil {
				return err
			}
		case string, float64, bool, nil:
		default:
			return fmt.Errorf("meta contains unsupported type: %T", v)
		}
	}

	return nil
}

func validateMetaArray(arr []interface{}, depth int) error {
	if depth > 4 {
		return fmt.Errorf("meta array depth exceeds maximum of 4")
	}

	for _, value := range arr {
		switch v := value.(type) {
		case map[string]interface{}:
			if err := validateMeta(v, depth+1); err != nil {
				return err
			}
		case []interface{}:
			if err := validateMetaArray(v, depth+1); err != nil {
				return err
			}
		case string, float64, bool, nil:
		default:
			return fmt.Errorf("meta array contains unsupported type: %T", v)
		}
	}

	return nil
}
