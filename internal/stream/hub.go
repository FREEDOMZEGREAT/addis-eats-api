package stream

import (
	"sync"
	"sync/atomic"
)

const (
	ClientSendBuffer = 16
)

type Client struct {
	userID string
	send   chan []byte
	done   chan struct{}
}

func (c *Client) Send() <-chan []byte {
	return c.send
}

func (c *Client) Done() <-chan struct{} {
	return c.done
}

type Metrics struct {
	OpenConnections int    `json:"open_connections"`
	DroppedClients  uint64 `json:"dropped_clients"`
	MessagesSent    uint64 `json:"messages_sent"`
}

type Hub struct {
	mu      sync.RWMutex
	clients map[*Client]struct{}
	byUser  map[string]map[*Client]struct{}
	dropped atomic.Uint64
	sent    atomic.Uint64
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[*Client]struct{}),
		byUser:  make(map[string]map[*Client]struct{}),
	}
}

func (h *Hub) Register(userID string, maxPerUser int) (*Client, bool) {
	if userID == "" || maxPerUser < 1 {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.byUser[userID]) >= maxPerUser {
		return nil, false
	}
	client := &Client{
		userID: userID,
		send:   make(chan []byte, ClientSendBuffer),
		done:   make(chan struct{}),
	}
	h.clients[client] = struct{}{}
	if h.byUser[userID] == nil {
		h.byUser[userID] = make(map[*Client]struct{})
	}
	h.byUser[userID][client] = struct{}{}
	return client, true
}

func (h *Hub) Remove(client *Client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[client]; !ok {
		return false
	}
	delete(h.clients, client)
	delete(h.byUser[client.userID], client)
	if len(h.byUser[client.userID]) == 0 {
		delete(h.byUser, client.userID)
	}
	close(client.done)
	return true
}

func (h *Hub) ToUser(userID string, message []byte) {
	h.mu.RLock()
	targets := make([]*Client, 0, len(h.byUser[userID]))
	for client := range h.byUser[userID] {
		targets = append(targets, client)
	}
	h.mu.RUnlock()

	for _, client := range targets {
		select {
		case <-client.Done():
		case client.send <- append([]byte(nil), message...):
			h.sent.Add(1)
		default:
			if h.Remove(client) {
				h.dropped.Add(1)
			}
		}
	}
}

func (h *Hub) Metrics() Metrics {
	h.mu.RLock()
	open := len(h.clients)
	h.mu.RUnlock()
	return Metrics{
		OpenConnections: open,
		DroppedClients:  h.dropped.Load(),
		MessagesSent:    h.sent.Load(),
	}
}
