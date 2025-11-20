package linkb

import (
	"encoding/json"

	"github.com/gin-gonic/gin"
	"github.com/gotify/server/v2/auth"
	"github.com/gotify/server/v2/model"
)

type MessageDatabase interface {
	CreateMessage(message *model.Message) error
	GetMessageByID(id uint) (*model.Message, error)
	GetApplicationByID(id uint) (*model.Application, error)
}

type Notifier interface {
	Notify(userID uint, message *model.MessageExternal)
}

type MessageHandler struct {
	DB           MessageDatabase
	Notifier     Notifier
	DedupeCache  *DedupeCache
	IDPrefix     string
	DedupeWindow int
}

func NewMessageHandler(db MessageDatabase, notifier Notifier, idPrefix string, dedupeWindow int) *MessageHandler {
	return &MessageHandler{
		DB:           db,
		Notifier:     notifier,
		DedupeCache:  NewDedupeCache(),
		IDPrefix:     idPrefix,
		DedupeWindow: dedupeWindow,
	}
}

func (h *MessageHandler) CreateMessage(ctx *gin.Context) {
	var req MessageCreateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		MsgInvalid(ctx, "Invalid request body", map[string]string{"error": err.Error()})
		return
	}

	if req.Payload.Urgency < -2 || req.Payload.Urgency > 10 {
		MsgInvalid(ctx, "Urgency must be between -2 and 10", map[string]string{"field": "payload.urgency"})
		return
	}

	appID := GetAppID(ctx)
	if appID == 0 {
		InternalError(ctx, "Application ID not found in context")
		return
	}

	if req.DedupeKey != "" {
		if existingID, found := h.DedupeCache.CheckDuplicate(req.Topic, req.DedupeKey); found {
			linkbID := existingID
			upstreamID, err := DecodeID(linkbID, h.IDPrefix)
			if err == nil {
				msg, err := h.DB.GetMessageByID(upstreamID)
				if err == nil && msg != nil {
					requestID := GetRequestID(ctx)
					response := GotifyToLinkB(msg, linkbID, requestID)
					ctx.JSON(200, response)
					return
				}
			}
		}
	}

	msgExternal := LinkBToGotify(&req, appID)
	msgInternal := toInternalMessage(msgExternal)

	if err := h.DB.CreateMessage(msgInternal); err != nil {
		UpstreamError(ctx, err)
		return
	}

	linkbID := GenerateID(msgInternal.ID, h.IDPrefix)

	ttl := h.DedupeWindow
	if req.Delivery != nil && req.Delivery.TTLSeconds > 0 {
		ttl = req.Delivery.TTLSeconds
	}
	if req.DedupeKey != "" && ttl > 0 {
		h.DedupeCache.Store(req.Topic, req.DedupeKey, linkbID, ttl)
	}

	h.Notifier.Notify(auth.GetUserID(ctx), toExternalMessage(msgInternal))

	requestID := GetRequestID(ctx)
	response := GotifyToLinkB(msgInternal, linkbID, requestID)
	ctx.JSON(201, response)
}

func (h *MessageHandler) GetMessage(ctx *gin.Context) {
	linkbID := ctx.Param("id")
	if linkbID == "" {
		NotFound(ctx)
		return
	}

	upstreamID, err := DecodeID(linkbID, h.IDPrefix)
	if err != nil {
		NotFound(ctx)
		return
	}

	msg, err := h.DB.GetMessageByID(upstreamID)
	if err != nil {
		InternalError(ctx, "Error retrieving message")
		return
	}

	if msg == nil {
		NotFound(ctx)
		return
	}

	app, err := h.DB.GetApplicationByID(msg.ApplicationID)
	if err != nil {
		InternalError(ctx, "Error retrieving application")
		return
	}

	userID := auth.GetUserID(ctx)
	if app == nil || app.UserID != userID {
		NotFound(ctx)
		return
	}

	requestID := GetRequestID(ctx)
	response := GotifyToLinkB(msg, linkbID, requestID)
	ctx.JSON(200, response)
}

func toInternalMessage(msg *model.MessageExternal) *model.Message {
	res := &model.Message{
		ID:            msg.ID,
		ApplicationID: msg.ApplicationID,
		Message:       msg.Message,
		Title:         msg.Title,
		Date:          msg.Date,
	}
	if msg.Priority != nil {
		res.Priority = *msg.Priority
	}

	if msg.Extras != nil {
		res.Extras, _ = json.Marshal(msg.Extras)
	}
	return res
}

func toExternalMessage(msg *model.Message) *model.MessageExternal {
	res := &model.MessageExternal{
		ID:            msg.ID,
		ApplicationID: msg.ApplicationID,
		Message:       msg.Message,
		Title:         msg.Title,
		Priority:      &msg.Priority,
		Date:          msg.Date,
	}
	if len(msg.Extras) != 0 {
		res.Extras = make(map[string]interface{})
		json.Unmarshal(msg.Extras, &res.Extras)
	}
	return res
}
