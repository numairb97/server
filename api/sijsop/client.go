package sijsop

import (
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/gotify/server/v2/model"
	"github.com/numairb97/sijsop"
)

const (
	writeWait = 2 * time.Second
)

type client struct {
	conn          net.Conn
	handler       *sijsop.Handler
	onClose       func(*client)
	write         chan *model.MessageExternal
	userID        uint
	token         string
	authenticated bool
	once          sync.Once
	mu            sync.Mutex
}

func newClient(conn net.Conn, protocol *sijsop.Definition, onClose func(*client)) *client {
	return &client{
		conn:          conn,
		handler:       protocol.Wrap(conn),
		write:         make(chan *model.MessageExternal, 10),
		onClose:       onClose,
		authenticated: false,
	}
}

// Close closes the connection.
func (c *client) Close() {
	c.once.Do(func() {
		c.handler.Close()
		c.conn.Close()
		close(c.write)
	})
}

// NotifyClose closes the connection and notifies that the connection was closed.
func (c *client) NotifyClose() {
	c.once.Do(func() {
		c.handler.Close()
		c.conn.Close()
		close(c.write)
		c.onClose(c)
	})
}

func (c *client) setAuthenticated(userID uint, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.authenticated = true
	c.userID = userID
	c.token = token
}

func (c *client) isAuthenticated() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.authenticated
}

func (c *client) getUserID() uint {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.userID
}

func (c *client) getToken() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token
}

func (c *client) startReading(handler *API) {
	defer c.NotifyClose()

	for {
		msg, err := c.handler.ReceiveNext()
		if err != nil {
			printSijsopError("ReadError", err)
			return
		}

		switch m := msg.(type) {
		case *AuthMessage:
			handler.handleAuth(c, m)
		case *SendMessageRequest:
			if !c.isAuthenticated() {
				c.sendError("Not authenticated")
				continue
			}
			handler.handleSendMessage(c, m)
		case *GetMessagesRequest:
			if !c.isAuthenticated() {
				c.sendError("Not authenticated")
				continue
			}
			handler.handleGetMessages(c, m)
		case *DeleteMessageRequest:
			if !c.isAuthenticated() {
				c.sendError("Not authenticated")
				continue
			}
			handler.handleDeleteMessage(c, m)
		case *PongMessage:
		default:
			c.sendError(fmt.Sprintf("Unknown message type: %s", msg.SijsopType()))
		}
	}
}

// startWriteHandler starts the write loop for sending messages to the client.
func (c *client) startWriteHandler(pingPeriod time.Duration) {
	pingTicker := time.NewTicker(pingPeriod)
	defer func() {
		c.NotifyClose()
		pingTicker.Stop()
	}()

	for {
		select {
		case message, ok := <-c.write:
			if !ok {
				return
			}

			notification := &NotificationMessage{Message: message}
			if err := c.handler.Send(notification); err != nil {
				printSijsopError("WriteError", err)
				return
			}
		case <-pingTicker.C:
			ping := &PingMessage{Timestamp: time.Now().Unix()}
			if err := c.handler.Send(ping); err != nil {
				printSijsopError("PingError", err)
				return
			}
		}
	}
}

func (c *client) sendError(errMsg string) {
	err := c.handler.Send(&ErrorMessage{Error: errMsg})
	if err != nil {
		printSijsopError("SendError", err)
	}
}

func printSijsopError(prefix string, err error) {
	if err != nil {
		fmt.Println("Sijsop:", prefix, err)
	}
}
