package api

import "time"

type MessageCreateRequest struct {
	Topic     string           `json:"topic" binding:"required"`
	Payload   MessagePayload   `json:"payload" binding:"required"`
	DedupeKey string           `json:"dedupe_key,omitempty"`
	Delivery  *MessageDelivery `json:"delivery,omitempty"`
}

type MessagePayload struct {
	Headline string                 `json:"headline,omitempty"`
	Body     string                 `json:"body" binding:"required"`
	Urgency  int                    `json:"urgency"`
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
	MessageID int    `json:"message_id"`
	Trace     string `json:"trace,omitempty"`
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Type    string                 `json:"type"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

type HealthResponse struct {
	Status        string `json:"status"`
	UptimeSeconds int64  `json:"uptime_seconds"`
}

type GotifyMessageRequest struct {
	Message  string                 `json:"message"`
	Title    string                 `json:"title,omitempty"`
	Priority int                    `json:"priority"`
	Extras   map[string]interface{} `json:"extras,omitempty"`
}

type GotifyMessageResponse struct {
	ID            int                    `json:"id"`
	ApplicationID int                    `json:"appid"`
	Message       string                 `json:"message"`
	Title         string                 `json:"title"`
	Priority      int                    `json:"priority"`
	Extras        map[string]interface{} `json:"extras,omitempty"`
	Date          time.Time              `json:"date"`
}
