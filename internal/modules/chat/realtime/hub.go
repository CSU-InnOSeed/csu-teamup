package realtime

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"csu-teamup/internal/modules/chat/domain"
	"csu-teamup/internal/shared"
	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 25 * time.Second
	maxMessageSize = 4096
	sendBuffer     = 32
)

// Hub keeps the WebSocket connections of this process. Messages are always
// written to PostgreSQL first, so a missed push is repaired by the next REST
// sync. Multiple instances each keep their own connections; clients that
// switch instances receive the missed messages through the REST history API.
type Hub struct {
	mu      sync.RWMutex
	clients map[shared.ID]map[*client]struct{}
}

type client struct {
	hub       *Hub
	conn      *websocket.Conn
	userID    shared.ID
	send      chan []byte
	closeOnce sync.Once
}

func NewHub() *Hub {
	return &Hub{clients: make(map[shared.ID]map[*client]struct{})}
}

// Serve upgrades the request and blocks until the connection closes. The
// caller must authenticate the user before calling it.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, user shared.ID, origins []string) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			return allowedOrigin(r, origins)
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{hub: h, conn: conn, userID: user, send: make(chan []byte, sendBuffer)}
	h.add(c)
	c.send <- []byte(`{"type":"connected"}`)
	go c.writePump()
	c.readPump()
}

func allowedOrigin(r *http.Request, origins []string) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	for _, allowed := range origins {
		if allowed == origin {
			return true
		}
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

func (h *Hub) add(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[c.userID] == nil {
		h.clients[c.userID] = make(map[*client]struct{})
	}
	h.clients[c.userID][c] = struct{}{}
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	peers := h.clients[c.userID]
	delete(peers, c)
	if len(peers) == 0 {
		delete(h.clients, c.userID)
	}
}

func (c *client) close() {
	c.closeOnce.Do(func() {
		c.hub.remove(c)
		close(c.send)
		_ = c.conn.Close()
	})
}

func (c *client) readPump() {
	defer c.close()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		// Clients send only heartbeats and close frames; payloads are ignored.
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (c *client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.close()
	}()
	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (h *Hub) send(recipients []shared.ID, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, user := range recipients {
		for c := range h.clients[user] {
			select {
			case c.send <- data:
			default:
				// A slow client will catch up through REST history.
			}
		}
	}
}

type messageCreatedEvent struct {
	Type           string             `json:"type"`
	ConversationID shared.ID          `json:"conversation_id,string"`
	Message        domain.ChatMessage `json:"message"`
}

func (h *Hub) MessageCreated(recipients []shared.ID, message domain.ChatMessage) {
	h.send(recipients, messageCreatedEvent{Type: "message.created", ConversationID: message.ConversationID, Message: message})
}

type conversationCreatedEvent struct {
	Type           string    `json:"type"`
	ConversationID shared.ID `json:"conversation_id,string"`
	RecruitmentID  shared.ID `json:"recruitment_id,string"`
	PeerID         shared.ID `json:"peer_id,string"`
}

func (h *Hub) ConversationCreated(recipient, conversation, recruitment, peer shared.ID) {
	h.send([]shared.ID{recipient}, conversationCreatedEvent{Type: "conversation.created", ConversationID: conversation,
		RecruitmentID: recruitment, PeerID: peer})
}

type conversationReadEvent struct {
	Type              string    `json:"type"`
	ConversationID    shared.ID `json:"conversation_id,string"`
	UserID            shared.ID `json:"user_id,string"`
	LastReadMessageID shared.ID `json:"last_read_message_id,string"`
}

func (h *Hub) ConversationRead(recipient, conversation, reader, lastRead shared.ID) {
	h.send([]shared.ID{recipient}, conversationReadEvent{Type: "conversation.read", ConversationID: conversation,
		UserID: reader, LastReadMessageID: lastRead})
}
