package stream

import (
	"sync"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/order"
)

// Event represents a real-time order update published to subscribers.
type Event struct {
	OrderID   string       `json:"order_id"`
	Status    order.Status `json:"status"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// Broker fans out order update events to active listeners.
type Broker struct {
	mu   sync.RWMutex
	subs map[string]map[chan Event]struct{}
}

// NewBroker constructs a new in-memory event broker.
func NewBroker() *Broker {
	return &Broker{
		subs: make(map[string]map[chan Event]struct{}),
	}
}

// Subscribe registers a buffered listener channel for updates to orderID.
// Call the returned unsubscribe function when the client disconnects.
func (b *Broker) Subscribe(orderID string) (<-chan Event, func()) {
	ch := make(chan Event, 16)
	b.mu.Lock()
	if b.subs[orderID] == nil {
		b.subs[orderID] = make(map[chan Event]struct{})
	}
	b.subs[orderID][ch] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			if set, ok := b.subs[orderID]; ok {
				delete(set, ch)
				if len(set) == 0 {
					delete(b.subs, orderID)
				}
			}
			b.mu.Unlock()
			close(ch)
		})
	}
	return ch, unsubscribe
}

// Publish sends an order update to all current subscribers without blocking.
func (b *Broker) Publish(ev Event) {
	b.mu.RLock()
	set := b.subs[ev.OrderID]
	for ch := range set {
		select {
		case ch <- ev:
		default:
			// Drop slow subscriber event rather than blocking order transitions.
		}
	}
	b.mu.RUnlock()
}
