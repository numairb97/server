package linkb

import (
	"encoding/json"
	"time"

	"github.com/gotify/server/v2/model"
)

func clampUrgency(urgency int) int {
	if urgency < -2 {
		return -2
	}
	if urgency > 10 {
		return 10
	}
	return urgency
}

func LinkBToGotify(req *MessageCreateRequest, appID uint) *model.MessageExternal {
	priority := clampUrgency(req.Payload.Urgency)

	extras := make(map[string]interface{})

	extras["linkb.topic"] = req.Topic

	if req.DedupeKey != "" {
		extras["linkb.dedupe_key"] = req.DedupeKey
	}

	if req.Delivery != nil {
		deliveryMap := make(map[string]interface{})
		deliveryMap["ttl_seconds"] = req.Delivery.TTLSeconds
		deliveryMap["silent"] = req.Delivery.Silent
		extras["linkb.delivery"] = deliveryMap
	}

	if req.Payload.Meta != nil {
		for k, v := range req.Payload.Meta {
			extras[k] = v
		}
	}

	return &model.MessageExternal{
		ApplicationID: appID,
		Title:         req.Payload.Headline,
		Message:       req.Payload.Body,
		Priority:      &priority,
		Extras:        extras,
		Date:          time.Now(),
	}
}

func GotifyToLinkB(msg *model.Message, linkbID string, requestID string) *MessageResponse {
	var extras map[string]interface{}
	if len(msg.Extras) > 0 {
		json.Unmarshal(msg.Extras, &extras)
	}

	topic := ""
	if extras != nil {
		if t, ok := extras["linkb.topic"].(string); ok {
			topic = t
		}
	}

	meta := make(map[string]interface{})
	if extras != nil {
		for k, v := range extras {
			if k != "linkb.topic" && k != "linkb.dedupe_key" && k != "linkb.delivery" {
				meta[k] = v
			}
		}
	}

	return &MessageResponse{
		ID:        linkbID,
		Topic:     topic,
		Headline:  msg.Title,
		Body:      msg.Message,
		Urgency:   msg.Priority,
		Meta:      meta,
		CreatedAt: msg.Date,
		Upstream: UpstreamInfo{
			MessageID: msg.ID,
			Trace:     requestID,
		},
	}
}
