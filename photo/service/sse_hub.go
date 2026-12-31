package service

import (
	"sync"

	"github.com/3dev/photo/model"
)

// SSEHub manages per-user real-time event channels safely for concurrent access.
type SSEHub struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan model.SSEEvent]struct{}
}

// NewSSEHub constructs an SSEHub.
func NewSSEHub() *SSEHub {
	return &SSEHub{
		subscribers: make(map[string]map[chan model.SSEEvent]struct{}),
	}
}

// Subscribe registers a buffered channel for userID.
func (h *SSEHub) Subscribe(userID string) chan model.SSEEvent {
	ch := make(chan model.SSEEvent, 16)
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subscribers[userID]; !ok {
		h.subscribers[userID] = make(map[chan model.SSEEvent]struct{})
	}
	h.subscribers[userID][ch] = struct{}{}
	return ch
}

// Unsubscribe removes and closes a subscriber channel.
func (h *SSEHub) Unsubscribe(userID string, ch chan model.SSEEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.subscribers[userID]; ok {
		if _, exists := set[ch]; exists {
			delete(set, ch)
			close(ch)
		}
		if len(set) == 0 {
			delete(h.subscribers, userID)
		}
	}
}

// Broadcast sends an event non-blockingly to all active subscribers for userID.
func (h *SSEHub) Broadcast(userID string, ev model.SSEEvent) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subscribers[userID] {
		select {
		case ch <- ev:
		default:
			// Slow consumer: drop event rather than blocking workers.
		}
	}
}
