package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gotify/server/v2/linkb/config"
	"github.com/gotify/server/v2/linkb/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestServer(t *testing.T) (*Server, *httptest.Server, func()) {
	dbPath := "test_linkb.db"
	db, err := database.New(dbPath)
	require.NoError(t, err)

	mockGotify := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/message" {
			resp := GotifyMessageResponse{
				ID:            123,
				ApplicationID: 1,
				Message:       "Test message",
				Title:         "Test title",
				Priority:      5,
				Date:          time.Now(),
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(resp)
		}
	}))

	conf := &config.Configuration{
		Server: config.ServerConfig{
			ListenAddr: "",
			Port:       "8081",
		},
		Database: config.DatabaseConfig{
			Path: dbPath,
		},
		Upstream: config.UpstreamConfig{
			URL:     mockGotify.URL,
			Timeout: 30,
		},
	}

	server := NewServer(conf, db)

	cleanup := func() {
		db.Close()
		mockGotify.Close()
		os.Remove(dbPath)
	}

	return server, mockGotify, cleanup
}

func TestHealthEndpoint(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/b/health", nil)
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp HealthResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, "ok", resp.Status)
	assert.GreaterOrEqual(t, resp.UptimeSeconds, int64(0))
}

func TestCreateMessageWithoutAuth(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	reqBody := MessageCreateRequest{
		Topic: "test-topic",
		Payload: MessagePayload{
			Body: "Test message",
		},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)

	var resp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, "auth.invalid", resp.Error.Type)
}

func TestCreateMessageWithInvalidAPIKey(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	reqBody := MessageCreateRequest{
		Topic: "test-topic",
		Payload: MessagePayload{
			Body: "Test message",
		},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("B-Api-Key", "short") // Too short
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestCreateMessageSuccess(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	reqBody := MessageCreateRequest{
		Topic: "test-topic",
		Payload: MessagePayload{
			Headline: "Test Headline",
			Body:     "Test message body",
			Urgency:  5,
			Meta: map[string]interface{}{
				"key1": "value1",
			},
		},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp MessageResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.ID)
	assert.Equal(t, "test-topic", resp.Topic)
	assert.Equal(t, "Test Headline", resp.Headline)
	assert.Equal(t, "Test message body", resp.Body)
	assert.Equal(t, 5, resp.Urgency)
	assert.Equal(t, 123, resp.Upstream.MessageID)
}

func TestCreateMessageWithInvalidTopic(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	reqBody := MessageCreateRequest{
		Topic: "invalid topic!", // Contains invalid characters
		Payload: MessagePayload{
			Body: "Test message",
		},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var resp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, "msg.invalid", resp.Error.Type)
}

func TestCreateMessageWithInvalidUrgency(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	reqBody := MessageCreateRequest{
		Topic: "test-topic",
		Payload: MessagePayload{
			Body:    "Test message",
			Urgency: 15, // Out of range
		},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var resp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, "msg.invalid", resp.Error.Type)
}

func TestGetMessageNotFound(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/b/v1/messages/nonexistent", nil)
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)

	var resp ErrorResponse
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err)
	assert.Equal(t, "msg.not_found", resp.Error.Type)
}

func TestCreateAndGetMessage(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	reqBody := MessageCreateRequest{
		Topic: "test-topic",
		Payload: MessagePayload{
			Headline: "Test Headline",
			Body:     "Test message body",
			Urgency:  3,
		},
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var createResp MessageResponse
	err := json.Unmarshal(w.Body.Bytes(), &createResp)
	require.NoError(t, err)

	req = httptest.NewRequest("GET", "/b/v1/messages/"+createResp.ID, nil)
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w = httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var getResp MessageResponse
	err = json.Unmarshal(w.Body.Bytes(), &getResp)
	require.NoError(t, err)
	assert.Equal(t, createResp.ID, getResp.ID)
	assert.Equal(t, createResp.Topic, getResp.Topic)
	assert.Equal(t, createResp.Body, getResp.Body)
}

func TestDeduplication(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	reqBody := MessageCreateRequest{
		Topic: "test-topic",
		Payload: MessagePayload{
			Body: "Test message",
		},
		DedupeKey: "unique-key-123",
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var firstResp MessageResponse
	err := json.Unmarshal(w.Body.Bytes(), &firstResp)
	require.NoError(t, err)

	req = httptest.NewRequest("POST", "/b/v1/messages", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("B-Api-Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") // Valid 40-char API key
	w = httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code) // Should return 200, not 201

	var secondResp MessageResponse
	err = json.Unmarshal(w.Body.Bytes(), &secondResp)
	require.NoError(t, err)
	assert.Equal(t, firstResp.ID, secondResp.ID) // Should return the same message
}

func TestRequestIDHeader(t *testing.T) {
	server, _, cleanup := setupTestServer(t)
	defer cleanup()

	req := httptest.NewRequest("GET", "/b/health", nil)
	w := httptest.NewRecorder()
	server.router.ServeHTTP(w, req)

	requestID := w.Header().Get("B-Request-Id")
	assert.NotEmpty(t, requestID)
}
