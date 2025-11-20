package api

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gotify/server/v2/linkb/config"
	"github.com/gotify/server/v2/linkb/database"
)

type Server struct {
	config    *config.Configuration
	db        *database.Database
	router    *gin.Engine
	startTime time.Time
}

func NewServer(conf *config.Configuration, db *database.Database) *Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestIDMiddleware())

	s := &Server{
		config:    conf,
		db:        db,
		router:    router,
		startTime: time.Now(),
	}

	s.setupRoutes()
	return s
}

func (s *Server) setupRoutes() {
	s.router.GET("/b/health", s.handleHealth)

	v1 := s.router.Group("/b/v1")
	v1.Use(s.authMiddleware())
	{
		v1.POST("/messages", s.handleCreateMessage)
		v1.GET("/messages/:id", s.handleGetMessage)
	}
}

func (s *Server) Run(addr string) error {
	return s.router.Run(addr)
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := uuid.New().String()
		c.Header("B-Request-Id", requestID)
		c.Next()
	}
}

func (s *Server) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("B-Api-Key")
		if apiKey == "" {
			s.errorResponse(c, http.StatusUnauthorized, "auth.invalid", "Missing B-Api-Key header", nil)
			c.Abort()
			return
		}

		if len(apiKey) < 40 {
			s.errorResponse(c, http.StatusUnauthorized, "auth.invalid", "Invalid B-Api-Key format", nil)
			c.Abort()
			return
		}

		c.Set("api_key", apiKey)
		c.Next()
	}
}

func (s *Server) handleHealth(c *gin.Context) {
	uptime := int64(time.Since(s.startTime).Seconds())
	c.JSON(http.StatusOK, HealthResponse{
		Status:        "ok",
		UptimeSeconds: uptime,
	})
}

func (s *Server) handleCreateMessage(c *gin.Context) {
	var req MessageCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		s.errorResponse(c, http.StatusBadRequest, "msg.invalid", "Invalid request body", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	topicPattern := regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	if len(req.Topic) < 1 || len(req.Topic) > 200 || !topicPattern.MatchString(req.Topic) {
		s.errorResponse(c, http.StatusBadRequest, "msg.invalid", "Invalid topic format", map[string]interface{}{
			"field": "topic",
		})
		return
	}

	if len(req.Payload.Body) == 0 || len(req.Payload.Body) > 20000 {
		s.errorResponse(c, http.StatusBadRequest, "msg.invalid", "Body must be between 1 and 20000 characters", map[string]interface{}{
			"field": "payload.body",
		})
		return
	}

	if req.Payload.Headline != "" && len(req.Payload.Headline) > 200 {
		s.errorResponse(c, http.StatusBadRequest, "msg.invalid", "Headline must be at most 200 characters", map[string]interface{}{
			"field": "payload.headline",
		})
		return
	}

	if req.Payload.Urgency < -2 || req.Payload.Urgency > 10 {
		s.errorResponse(c, http.StatusBadRequest, "msg.invalid", "Urgency must be between -2 and 10", map[string]interface{}{
			"field": "payload.urgency",
		})
		return
	}

	apiKey := c.GetString("api_key")
	if req.DedupeKey != "" {
		existing, err := s.db.GetMessageByDedupeKey(req.Topic, req.DedupeKey)
		if err != nil {
			s.errorResponse(c, http.StatusInternalServerError, "internal", "Database error", nil)
			return
		}
		if existing != nil {
			resp := s.buildMessageResponse(existing)
			c.JSON(http.StatusOK, resp)
			return
		}
	}

	gotifyResp, err := s.sendToGotify(apiKey, &req)
	if err != nil {
		s.errorResponse(c, http.StatusBadGateway, "upstream.error", fmt.Sprintf("Failed to send to upstream: %v", err), nil)
		return
	}

	linkbID := s.generateMessageID()

	metaJSON := ""
	if req.Payload.Meta != nil {
		metaBytes, _ := json.Marshal(req.Payload.Meta)
		metaJSON = string(metaBytes)
	}

	dbMsg := &database.LinkBMessage{
		ID:             linkbID,
		Topic:          req.Topic,
		Headline:       req.Payload.Headline,
		Body:           req.Payload.Body,
		Urgency:        req.Payload.Urgency,
		Meta:           metaJSON,
		DedupeKey:      req.DedupeKey,
		CreatedAt:      gotifyResp.Date,
		UpstreamMsgID:  gotifyResp.ID,
		UpstreamTrace:  "", // Could be populated with additional tracing info
		GotifyAppToken: apiKey,
	}

	if err := s.db.CreateMessage(dbMsg); err != nil {
		s.errorResponse(c, http.StatusInternalServerError, "internal", "Failed to store message", nil)
		return
	}

	resp := s.buildMessageResponse(dbMsg)
	c.JSON(http.StatusCreated, resp)
}

func (s *Server) handleGetMessage(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		s.errorResponse(c, http.StatusBadRequest, "msg.invalid", "Missing message ID", nil)
		return
	}

	msg, err := s.db.GetMessageByID(id)
	if err != nil {
		s.errorResponse(c, http.StatusInternalServerError, "internal", "Database error", nil)
		return
	}

	if msg == nil {
		s.errorResponse(c, http.StatusNotFound, "msg.not_found", "Message not found", nil)
		return
	}

	resp := s.buildMessageResponse(msg)
	c.JSON(http.StatusOK, resp)
}

func (s *Server) sendToGotify(apiKey string, req *MessageCreateRequest) (*GotifyMessageResponse, error) {
	gotifyReq := GotifyMessageRequest{
		Message:  req.Payload.Body,
		Title:    req.Payload.Headline,
		Priority: req.Payload.Urgency,
		Extras:   req.Payload.Meta,
	}

	reqBody, err := json.Marshal(gotifyReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/message?token=%s", s.config.Upstream.URL, apiKey)
	httpReq, err := http.NewRequest("POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout: time.Duration(s.config.Upstream.Timeout) * time.Second,
	}
	httpResp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if httpResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream returned status %d: %s", httpResp.StatusCode, string(respBody))
	}

	var gotifyResp GotifyMessageResponse
	if err := json.Unmarshal(respBody, &gotifyResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &gotifyResp, nil
}

func (s *Server) buildMessageResponse(msg *database.LinkBMessage) MessageResponse {
	var meta map[string]interface{}
	if msg.Meta != "" {
		json.Unmarshal([]byte(msg.Meta), &meta)
	}

	return MessageResponse{
		ID:        msg.ID,
		Topic:     msg.Topic,
		Headline:  msg.Headline,
		Body:      msg.Body,
		Urgency:   msg.Urgency,
		Meta:      meta,
		CreatedAt: msg.CreatedAt,
		Upstream: UpstreamInfo{
			MessageID: msg.UpstreamMsgID,
			Trace:     msg.UpstreamTrace,
		},
	}
}

func (s *Server) generateMessageID() string {
	bytes := make([]byte, 16)
	rand.Read(bytes)
	return "bmsg_" + hex.EncodeToString(bytes)
}

func (s *Server) errorResponse(c *gin.Context, status int, errType, message string, details map[string]interface{}) {
	c.JSON(status, ErrorResponse{
		Error: ErrorDetail{
			Type:    errType,
			Message: message,
			Details: details,
		},
	})
}
