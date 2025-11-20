package linkb

import "time"

type MessageCreateRequest struct {
	Topic     string           `json:"topic" binding:"required,min=1,max=200"`
	Payload   MessagePayload   `json:"payload" binding:"required"`
	DedupeKey string           `json:"dedupe_key,omitempty"`
	Delivery  *MessageDelivery `json:"delivery,omitempty"`
}

type MessagePayload struct {
	Headline string                 `json:"headline,omitempty"`
	Body     string                 `json:"body" binding:"required,max=20000"`
	Urgency  int                    `json:"urgency,omitempty"`
	Meta     map[string]interface{} `json:"meta,omitempty"`
}

type MessageDelivery struct {
	TTLSeconds int  `json:"ttl_seconds,omitempty"`
	Silent     bool `json:"silent,omitempty"`
}

type MessageResponse struct {
	ID        string                 `json:"id"`
	Topic     string                 `json:"topic"`
	Headline  string                 `json:"headline,omitempty"`
	Body      string                 `json:"body"`
	Urgency   int                    `json:"urgency"`
	Meta      map[string]interface{} `json:"meta,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
	Upstream  UpstreamInfo           `json:"upstream"`
}

type UpstreamInfo struct {
	MessageID uint   `json:"message_id"`
	Trace     string `json:"trace,omitempty"`
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Type    string            `json:"type"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

type HealthResponse struct {
	Status        string `json:"status"`
	UptimeSeconds int64  `json:"uptime_seconds"`
}
