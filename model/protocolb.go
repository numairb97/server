package model

import "time"

type ProtocolBMessage struct {
	ID         uint   `gorm:"autoIncrement;primaryKey;index"`
	BMessageID string `gorm:"type:varchar(50);uniqueIndex:uix_protocolb_bmessage_id"` // bmsg_... format
	MessageID  uint   `gorm:"index"`                                                  // Reference to internal Message
	Topic      string `gorm:"type:varchar(200);index"`
	DedupeKey  string `gorm:"type:varchar(200);index"`
	UserID     uint   `gorm:"index"`
	CreatedAt  time.Time
	TTLSeconds int
	Silent     bool
}

type ProtocolBMessageCreate struct {
	Topic     string             `json:"topic" binding:"required"`
	Payload   ProtocolBPayload   `json:"payload" binding:"required"`
	DedupeKey *string            `json:"dedupe_key,omitempty"`
	Delivery  *ProtocolBDelivery `json:"delivery,omitempty"`
}

type ProtocolBPayload struct {
	Headline *string                `json:"headline,omitempty"`
	Body     string                 `json:"body" binding:"required"`
	Urgency  *int                   `json:"urgency,omitempty"`
	Meta     map[string]interface{} `json:"meta,omitempty"`
}

type ProtocolBDelivery struct {
	TTLSeconds *int  `json:"ttl_seconds,omitempty"`
	Silent     *bool `json:"silent,omitempty"`
}

type ProtocolBMessageResponse struct {
	ID        string                 `json:"id"`
	Topic     string                 `json:"topic"`
	Headline  string                 `json:"headline,omitempty"`
	Body      string                 `json:"body"`
	Urgency   int                    `json:"urgency"`
	Meta      map[string]interface{} `json:"meta,omitempty"`
	CreatedAt string                 `json:"created_at"`
	Upstream  ProtocolBUpstream      `json:"upstream"`
}

type ProtocolBUpstream struct {
	MessageID uint   `json:"message_id"`
	Trace     string `json:"trace,omitempty"`
}

type ProtocolBError struct {
	Error ProtocolBErrorDetail `json:"error"`
}

type ProtocolBErrorDetail struct {
	Type    string                 `json:"type"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

type ProtocolBHealth struct {
	Status        string `json:"status"`
	UptimeSeconds int64  `json:"uptime_seconds"`
}
