package notification

import "sync"

const defaultChannelSize = 256

// SubscribeFilter controls which events a subscriber receives.
// An empty filter matches all events.
type SubscribeFilter struct {
	EventTypes []EventType // If non-empty, only matching event types are delivered.
	Categories []Category  // If non-empty, only events in matching categories are delivered.
}

// matches reports whether the filter accepts the given event.
func (f SubscribeFilter) matches(e Event) bool {
	if len(f.EventTypes) > 0 && !eventTypeIn(e.Notification.Type, f.EventTypes) {
		return false
	}
	if len(f.Categories) > 0 && !categoryIn(e.Notification.Category(), f.Categories) {
		return false
	}
	return true
}

func categoryIn(category Category, categories []Category) bool {
	for _, candidate := range categories {
		if candidate == category {
			return true
		}
	}
	return false
}

// Handler is a callback that processes a notification event.
// Handlers are invoked asynchronously and must not block for extended periods.
type Handler func(Event)

type subscriber struct {
	id      uint64
	filter  SubscribeFilter
	ch      chan Event
	handler Handler
	done    chan struct{}
}

// EventBus is an in-process publish/subscribe hub for notification events.
// It is safe for concurrent use. Subscribers receive events on bounded channels;
// if a subscriber falls behind, the oldest unprocessed event is dropped.
type EventBus struct {
	mu          sync.RWMutex
	subscribers map[uint64]*subscriber
	nextID      uint64
}

// NewEventBus creates a new EventBus ready for use.
func NewEventBus() *EventBus {
	return &EventBus{
		subscribers: make(map[uint64]*subscriber),
	}
}

// Subscribe registers a handler to receive events matching the given filter.
// It returns an unsubscribe function that must be called to stop delivery
// and release resources. The handler runs in its own goroutine.
func (b *EventBus) Subscribe(filter SubscribeFilter, handler Handler) func() {
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	s := &subscriber{
		id:      id,
		filter:  filter,
		ch:      make(chan Event, defaultChannelSize),
		handler: handler,
		done:    make(chan struct{}),
	}
	b.subscribers[id] = s
	b.mu.Unlock()

	go s.run()

	return func() {
		b.mu.Lock()
		_, ok := b.subscribers[id]
		if ok {
			delete(b.subscribers, id)
			close(s.ch)
		}
		b.mu.Unlock()
		<-s.done
	}
}

// run drains the subscriber's channel and calls the handler for each event.
func (s *subscriber) run() {
	defer close(s.done)
	for e := range s.ch {
		s.handler(e)
	}
}

// Publish sends an event to all subscribers whose filters match.
// It is non-blocking: if a subscriber's channel is full, the oldest
// pending event is dropped to make room.
func (b *EventBus) Publish(event Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, s := range b.subscribers {
		if !s.filter.matches(event) {
			continue
		}
		select {
		case s.ch <- event:
		default:
			// Channel full — drop oldest to make room.
			select {
			case <-s.ch:
			default:
			}
			select {
			case s.ch <- event:
			default:
			}
		}
	}
}

// SubscriberCount returns the number of active subscribers.
func (b *EventBus) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subscribers)
}
