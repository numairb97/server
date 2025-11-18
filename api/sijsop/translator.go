package sijsop

import (
	"github.com/gotify/server/v2/model"
	"github.com/numairb97/sijsop"
)

type AuthMessage struct {
	Token string `json:"token"`
}

func (m *AuthMessage) SijsopType() string {
	return "auth"
}

func (m *AuthMessage) New() sijsop.Message {
	return &AuthMessage{}
}

type AuthResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
	UserID  uint   `json:"user_id,omitempty"`
}

func (m *AuthResponse) SijsopType() string {
	return "auth_response"
}

func (m *AuthResponse) New() sijsop.Message {
	return &AuthResponse{}
}

type SendMessageRequest struct {
	Message  string                 `json:"message"`
	Title    string                 `json:"title,omitempty"`
	Priority *int                   `json:"priority,omitempty"`
	Extras   map[string]interface{} `json:"extras,omitempty"`
}

func (m *SendMessageRequest) SijsopType() string {
	return "send_message"
}

func (m *SendMessageRequest) New() sijsop.Message {
	return &SendMessageRequest{}
}

type SendMessageResponse struct {
	Success bool                   `json:"success"`
	Error   string                 `json:"error,omitempty"`
	Message *model.MessageExternal `json:"message,omitempty"`
}

func (m *SendMessageResponse) SijsopType() string {
	return "send_message_response"
}

func (m *SendMessageResponse) New() sijsop.Message {
	return &SendMessageResponse{}
}

type GetMessagesRequest struct {
	Limit         int   `json:"limit,omitempty"`
	Since         uint  `json:"since,omitempty"`
	ApplicationID *uint `json:"application_id,omitempty"`
}

func (m *GetMessagesRequest) SijsopType() string {
	return "get_messages"
}

func (m *GetMessagesRequest) New() sijsop.Message {
	return &GetMessagesRequest{}
}

type GetMessagesResponse struct {
	Success  bool                     `json:"success"`
	Error    string                   `json:"error,omitempty"`
	Messages []*model.MessageExternal `json:"messages,omitempty"`
	Paging   *model.Paging            `json:"paging,omitempty"`
}

func (m *GetMessagesResponse) SijsopType() string {
	return "get_messages_response"
}

func (m *GetMessagesResponse) New() sijsop.Message {
	return &GetMessagesResponse{}
}

type DeleteMessageRequest struct {
	MessageID     *uint `json:"message_id,omitempty"`
	ApplicationID *uint `json:"application_id,omitempty"`
	DeleteAll     bool  `json:"delete_all,omitempty"`
}

func (m *DeleteMessageRequest) SijsopType() string {
	return "delete_message"
}

func (m *DeleteMessageRequest) New() sijsop.Message {
	return &DeleteMessageRequest{}
}

type DeleteMessageResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

func (m *DeleteMessageResponse) SijsopType() string {
	return "delete_message_response"
}

func (m *DeleteMessageResponse) New() sijsop.Message {
	return &DeleteMessageResponse{}
}

type NotificationMessage struct {
	Message *model.MessageExternal `json:"message"`
}

func (m *NotificationMessage) SijsopType() string {
	return "notification"
}

func (m *NotificationMessage) New() sijsop.Message {
	return &NotificationMessage{}
}

type PingMessage struct {
	Timestamp int64 `json:"timestamp"`
}

func (m *PingMessage) SijsopType() string {
	return "ping"
}

func (m *PingMessage) New() sijsop.Message {
	return &PingMessage{}
}

type PongMessage struct {
	Timestamp int64 `json:"timestamp"`
}

func (m *PongMessage) SijsopType() string {
	return "pong"
}

func (m *PongMessage) New() sijsop.Message {
	return &PongMessage{}
}

type ErrorMessage struct {
	Error string `json:"error"`
}

func (m *ErrorMessage) SijsopType() string {
	return "error"
}

func (m *ErrorMessage) New() sijsop.Message {
	return &ErrorMessage{}
}
