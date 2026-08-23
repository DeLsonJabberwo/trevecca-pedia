package database

import (
	"sync"
	"time"

	"github.com/lib/pq"
)

type EventHub struct {
	listener    *pq.Listener
	mu          sync.Mutex
	subscribers map[chan string]struct{}
	history     []string
}

func NewEventHub(databaseURL, channel string) (*EventHub, error) {
	listener := pq.NewListener(databaseURL, 2*time.Second, 30*time.Second, nil)
	if err := listener.Listen(channel); err != nil {
		listener.Close()
		return nil, err
	}
	hub := &EventHub{listener: listener, subscribers: make(map[chan string]struct{})}
	go hub.run()
	return hub, nil
}

func (h *EventHub) Close() error {
	return h.listener.Close()
}

func (h *EventHub) Subscribe(lastEventID string) (<-chan string, []string, func()) {
	updates := make(chan string, 256)
	h.mu.Lock()
	h.subscribers[updates] = struct{}{}
	replay := h.eventsAfter(lastEventID)
	h.mu.Unlock()

	return updates, replay, func() {
		h.mu.Lock()
		delete(h.subscribers, updates)
		h.mu.Unlock()
	}
}

func (h *EventHub) run() {
	for notification := range h.listener.Notify {
		if notification == nil {
			h.broadcast("")
			continue
		}
		h.broadcast(notification.Extra)
	}
}

func (h *EventHub) broadcast(eventID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if eventID != "" {
		h.history = append(h.history, eventID)
		if len(h.history) > 256 {
			h.history = h.history[len(h.history)-256:]
		}
	}
	for subscriber := range h.subscribers {
		select {
		case subscriber <- eventID:
		default:
		}
	}
}

func (h *EventHub) eventsAfter(eventID string) []string {
	if eventID == "" {
		return nil
	}
	for index := len(h.history) - 1; index >= 0; index-- {
		if h.history[index] == eventID {
			return append([]string(nil), h.history[index+1:]...)
		}
	}
	return nil
}
