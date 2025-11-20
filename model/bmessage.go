package model

import (
	"time"
)

type BMessage struct {
	ID                string `gorm:"primaryKey"`
	Topic             string `gorm:"index"`
	DedupeKey         string `gorm:"index"`
	UpstreamMessageID uint   `gorm:"index"`
	UserID            uint   `gorm:"index"`
	CreatedAt         time.Time
	ExpiresAt         *time.Time
}

type BMessageCreateRequest struct {
	Topic     string            `json:"topic" binding:"required"`
	Payload   BMessagePayload   `json:"payload" binding:"required"`
	DedupeKey string            `json:"dedupe_key,omitempty"`
	Delivery  *BMessageDelivery `json:"delivery,omitempty"`
}

type BMessagePayload struct {
	Headline string                 `json:"headline,omitempty"`
	Body     string                 `json:"body" binding:"required"`
	Urgency  int                    `json:"urgency,omitempty"`
	Meta     map[string]interface{} `json:"meta,omitempty"`
}

type BMessageDelivery struct {
	TTLSeconds int  `json:"ttl_seconds,omitempty"`
	Silent     bool `json:"silent,omitempty"`
}

type BMessageResponse struct {
	ID        string                 `json:"id"`
	Topic     string                 `json:"topic"`
	Headline  string                 `json:"headline,omitempty"`
	Body      string                 `json:"body"`
	Urgency   int                    `json:"urgency"`
	Meta      map[string]interface{} `json:"meta,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
	Upstream  BMessageUpstream       `json:"upstream"`
}

type BMessageUpstream struct {
	MessageID uint   `json:"message_id"`
	Trace     string `json:"trace,omitempty"`
}

type BErrorResponse struct {
	Error BError `json:"error"`
}

type BError struct {
	Type    string                 `json:"type"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

type BHealthResponse struct {
	Status        string `json:"status"`
	UptimeSeconds int64  `json:"uptime_seconds"`
}
