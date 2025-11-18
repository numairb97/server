package sijsop

import (
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/gotify/server/v2/model"
	"github.com/numairb97/sijsop"
)

type Database interface {
	GetApplicationByToken(token string) (*model.Application, error)
	GetClientByToken(token string) (*model.Client, error)
	GetUserByID(id uint) (*model.User, error)
	GetMessagesByUserSince(userID uint, limit int, since uint) ([]*model.Message, error)
	GetMessagesByApplicationSince(appID uint, limit int, since uint) ([]*model.Message, error)
	GetApplicationByID(id uint) (*model.Application, error)
	GetMessageByID(id uint) (*model.Message, error)
	DeleteMessageByID(id uint) error
	DeleteMessagesByUser(userID uint) error
	DeleteMessagesByApplication(applicationID uint) error
	CreateMessage(message *model.Message) error
}

type API struct {
	clients     map[uint][]*client
	lock        sync.RWMutex
	pingPeriod  time.Duration
	pongTimeout time.Duration
	protocol    *sijsop.Definition
	db          Database
}

// New creates a new instance of API.
func New(pingPeriod, pongTimeout time.Duration, db Database) *API {
	protocol := &sijsop.Definition{}
	protocol.Register(
		&AuthMessage{},
		&AuthResponse{},
		&SendMessageRequest{},
		&SendMessageResponse{},
		&GetMessagesRequest{},
		&GetMessagesResponse{},
		&DeleteMessageRequest{},
		&DeleteMessageResponse{},
		&NotificationMessage{},
		&PingMessage{},
		&PongMessage{},
		&ErrorMessage{},
	)

	return &API{
		clients:     make(map[uint][]*client),
		pingPeriod:  pingPeriod,
		pongTimeout: pingPeriod + pongTimeout,
		protocol:    protocol,
		db:          db,
	}
}

func (a *API) HandleConnection(conn net.Conn) {
	client := newClient(conn, a.protocol, a.remove)
	go client.startReading(a)
	go client.startWriteHandler(a.pingPeriod)
}

// Notify notifies the clients with the given userID that a new message was created.
func (a *API) Notify(userID uint, msg *model.MessageExternal) {
	a.lock.RLock()
	defer a.lock.RUnlock()
	if clients, ok := a.clients[userID]; ok {
		for _, c := range clients {
			select {
			case c.write <- msg:
			default:
			}
		}
	}
}

// NotifyDeletedUser closes existing connections for the given user.
func (a *API) NotifyDeletedUser(userID uint) error {
	a.lock.Lock()
	defer a.lock.Unlock()
	if clients, ok := a.clients[userID]; ok {
		for _, client := range clients {
			client.Close()
		}
		delete(a.clients, userID)
	}
	return nil
}

// NotifyDeletedClient closes existing connections with the given token.
func (a *API) NotifyDeletedClient(userID uint, token string) {
	a.lock.Lock()
	defer a.lock.Unlock()
	if clients, ok := a.clients[userID]; ok {
		for i := len(clients) - 1; i >= 0; i-- {
			client := clients[i]
			if client.token == token {
				client.Close()
				clients = append(clients[:i], clients[i+1:]...)
			}
		}
		a.clients[userID] = clients
	}
}

// Close closes all client connections.
func (a *API) Close() {
	a.lock.Lock()
	defer a.lock.Unlock()

	for _, clients := range a.clients {
		for _, client := range clients {
			client.Close()
		}
	}
	for k := range a.clients {
		delete(a.clients, k)
	}
}

func (a *API) remove(remove *client) {
	a.lock.Lock()
	defer a.lock.Unlock()
	if userIDClients, ok := a.clients[remove.userID]; ok {
		for i, client := range userIDClients {
			if client == remove {
				a.clients[remove.userID] = append(userIDClients[:i], userIDClients[i+1:]...)
				break
			}
		}
	}
}

func (a *API) register(client *client) {
	a.lock.Lock()
	defer a.lock.Unlock()
	a.clients[client.userID] = append(a.clients[client.userID], client)
}

func (a *API) handleAuth(c *client, msg *AuthMessage) {
	clientToken, err := a.db.GetClientByToken(msg.Token)
	if err == nil && clientToken != nil {
		c.setAuthenticated(clientToken.UserID, msg.Token)
		a.register(c)
		err := c.handler.Send(&AuthResponse{
			Success: true,
			UserID:  clientToken.UserID,
		})
		if err != nil {
			printSijsopError("AuthResponseError", err)
		}
		return
	}

	appToken, err := a.db.GetApplicationByToken(msg.Token)
	if err == nil && appToken != nil {
		c.setAuthenticated(appToken.UserID, msg.Token)
		a.register(c)
		err := c.handler.Send(&AuthResponse{
			Success: true,
			UserID:  appToken.UserID,
		})
		if err != nil {
			printSijsopError("AuthResponseError", err)
		}
		return
	}

	err = c.handler.Send(&AuthResponse{
		Success: false,
		Error:   "Invalid token",
	})
	if err != nil {
		printSijsopError("AuthResponseError", err)
	}
}

func (a *API) handleSendMessage(c *client, msg *SendMessageRequest) {
	application, err := a.db.GetApplicationByToken(c.getToken())
	if err != nil || application == nil {
		c.handler.Send(&SendMessageResponse{
			Success: false,
			Error:   "Invalid application token",
		})
		return
	}

	msgExternal := &model.MessageExternal{
		ApplicationID: application.ID,
		Message:       msg.Message,
		Title:         msg.Title,
		Priority:      msg.Priority,
		Extras:        msg.Extras,
		Date:          time.Now(),
	}

	if msgExternal.Title == "" {
		msgExternal.Title = application.Name
	}

	if msgExternal.Priority == nil {
		msgExternal.Priority = &application.DefaultPriority
	}

	msgInternal := toInternalMessage(msgExternal)
	err = a.db.CreateMessage(msgInternal)
	if err != nil {
		c.handler.Send(&SendMessageResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to create message: %v", err),
		})
		return
	}

	msgExternal.ID = msgInternal.ID

	c.handler.Send(&SendMessageResponse{
		Success: true,
		Message: msgExternal,
	})

	a.Notify(c.getUserID(), msgExternal)
}

func (a *API) handleGetMessages(c *client, msg *GetMessagesRequest) {
	limit := msg.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}

	var messages []*model.Message
	var err error

	if msg.ApplicationID != nil {
		app, err := a.db.GetApplicationByID(*msg.ApplicationID)
		if err != nil || app == nil || app.UserID != c.getUserID() {
			c.handler.Send(&GetMessagesResponse{
				Success: false,
				Error:   "Application not found",
			})
			return
		}
		messages, err = a.db.GetMessagesByApplicationSince(*msg.ApplicationID, limit+1, msg.Since)
	} else {
		messages, err = a.db.GetMessagesByUserSince(c.getUserID(), limit+1, msg.Since)
	}

	if err != nil {
		c.handler.Send(&GetMessagesResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to get messages: %v", err),
		})
		return
	}

	paging := &model.Paging{
		Limit: limit,
		Since: msg.Since,
	}

	useMessages := messages
	if len(messages) > limit {
		useMessages = messages[:len(messages)-1]
		paging.Since = useMessages[len(useMessages)-1].ID
	}
	paging.Size = len(useMessages)

	c.handler.Send(&GetMessagesResponse{
		Success:  true,
		Messages: toExternalMessages(useMessages),
		Paging:   paging,
	})
}

func (a *API) handleDeleteMessage(c *client, msg *DeleteMessageRequest) {
	if msg.DeleteAll {
		err := a.db.DeleteMessagesByUser(c.getUserID())
		if err != nil {
			c.handler.Send(&DeleteMessageResponse{
				Success: false,
				Error:   fmt.Sprintf("Failed to delete messages: %v", err),
			})
			return
		}
		c.handler.Send(&DeleteMessageResponse{Success: true})
		return
	}

	if msg.ApplicationID != nil {
		app, err := a.db.GetApplicationByID(*msg.ApplicationID)
		if err != nil || app == nil || app.UserID != c.getUserID() {
			c.handler.Send(&DeleteMessageResponse{
				Success: false,
				Error:   "Application not found",
			})
			return
		}
		err = a.db.DeleteMessagesByApplication(*msg.ApplicationID)
		if err != nil {
			c.handler.Send(&DeleteMessageResponse{
				Success: false,
				Error:   fmt.Sprintf("Failed to delete messages: %v", err),
			})
			return
		}
		c.handler.Send(&DeleteMessageResponse{Success: true})
		return
	}

	if msg.MessageID != nil {
		message, err := a.db.GetMessageByID(*msg.MessageID)
		if err != nil || message == nil {
			c.handler.Send(&DeleteMessageResponse{
				Success: false,
				Error:   "Message not found",
			})
			return
		}

		app, err := a.db.GetApplicationByID(message.ApplicationID)
		if err != nil || app == nil || app.UserID != c.getUserID() {
			c.handler.Send(&DeleteMessageResponse{
				Success: false,
				Error:   "Message not found",
			})
			return
		}

		err = a.db.DeleteMessageByID(*msg.MessageID)
		if err != nil {
			c.handler.Send(&DeleteMessageResponse{
				Success: false,
				Error:   fmt.Sprintf("Failed to delete message: %v", err),
			})
			return
		}
		c.handler.Send(&DeleteMessageResponse{Success: true})
		return
	}

	c.handler.Send(&DeleteMessageResponse{
		Success: false,
		Error:   "No message ID or application ID specified",
	})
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
	return res
}

func toExternalMessages(msgs []*model.Message) []*model.MessageExternal {
	res := make([]*model.MessageExternal, len(msgs))
	for i := range msgs {
		res[i] = toExternalMessage(msgs[i])
	}
	return res
}
