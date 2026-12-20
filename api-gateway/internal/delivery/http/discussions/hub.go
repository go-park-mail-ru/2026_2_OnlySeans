package discussions

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

type Hub struct {
	mu    sync.Mutex
	rooms map[uuid.UUID]map[*client]struct{}
}

type client struct {
	cancel   context.CancelFunc
	outgoing chan []byte
}

func NewClient(cancel context.CancelFunc) *client {
	return &client{
		cancel:   cancel,
		outgoing: make(chan []byte, 32),
	}
}

func NewHub() *Hub {
	return &Hub{
		mu:    sync.Mutex{},
		rooms: make(map[uuid.UUID]map[*client]struct{}),
	}
}

func (h *Hub) joinDiscussion(discussionID uuid.UUID, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, exists := h.rooms[discussionID]
	if !exists {
		room = make(map[*client]struct{})
		h.rooms[discussionID] = room
	}

	room[c] = struct{}{}
}

func (h *Hub) leaveDiscussion(discussionID uuid.UUID, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, exists := h.rooms[discussionID]

	if !exists {
		return
	}

	delete(room, c)

	if len(room) == 0 {
		delete(h.rooms, discussionID)
	}
}

func (h *Hub) broadcastMessage(discussionID uuid.UUID, message []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, exists := h.rooms[discussionID]
	if !exists {
		return
	}

	for c := range room {
		select {
		case c.outgoing <- message:
		default:
			delete(room, c)
			c.cancel()
		}
	}

	if len(room) == 0 {
		delete(h.rooms, discussionID)
	}
}
