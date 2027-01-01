package notification

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestEventBusSubscribePublish(t *testing.T) {
	bus := NewEventBus()
	received := make(chan Event, 1)

	unsub := bus.Subscribe(SubscribeFilter{}, func(e Event) {
		received <- e
	})
	defer unsub()

	n := New(EventRefreshComplete, SeverityInfo, "test")
	bus.Publish(Event{Notification: n})

	select {
	case e := <-received:
		if e.Notification.ID != n.ID {
			t.Errorf("received ID = %q, want %q", e.Notification.ID, n.ID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestEventBusFilterByEventType(t *testing.T) {
	bus := NewEventBus()
	received := make(chan Event, 10)

	unsub := bus.Subscribe(SubscribeFilter{
		EventTypes: []EventType{EventSecurityScanComplete},
	}, func(e Event) {
		received <- e
	})
	defer unsub()

	bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "refresh")})
	bus.Publish(Event{Notification: New(EventSecurityScanComplete, SeverityWarning, "scan")})
	bus.Publish(Event{Notification: New(EventCommandComplete, SeverityInfo, "cmd")})

	select {
	case e := <-received:
		if e.Notification.Type != EventSecurityScanComplete {
			t.Errorf("received type = %q, want %q", e.Notification.Type, EventSecurityScanComplete)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for filtered event")
	}

	// Ensure no other events were delivered.
	select {
	case e := <-received:
		t.Errorf("unexpected event: %q", e.Notification.Type)
	case <-time.After(200 * time.Millisecond):
		// expected
	}
}

func TestEventBusFilterByCategory(t *testing.T) {
	bus := NewEventBus()
	received := make(chan Event, 10)

	unsub := bus.Subscribe(SubscribeFilter{
		Categories: []Category{CategorySecurity},
	}, func(e Event) {
		received <- e
	})
	defer unsub()

	bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "refresh")})
	bus.Publish(Event{Notification: New(EventSecurityScanComplete, SeverityWarning, "scan")})
	bus.Publish(Event{Notification: New(EventSecurityFixComplete, SeveritySuccess, "fix")})

	count := 0
	timeout := time.After(2 * time.Second)
	for count < 2 {
		select {
		case e := <-received:
			if e.Notification.Category() != CategorySecurity {
				t.Errorf("received category = %q, want %q", e.Notification.Category(), CategorySecurity)
			}
			count++
		case <-timeout:
			t.Fatalf("received %d events, want 2", count)
		}
	}
}

func TestEventBusFanOut(t *testing.T) {
	bus := NewEventBus()
	var count1, count2 atomic.Int32

	unsub1 := bus.Subscribe(SubscribeFilter{}, func(e Event) { count1.Add(1) })
	unsub2 := bus.Subscribe(SubscribeFilter{}, func(e Event) { count2.Add(1) })
	defer unsub1()
	defer unsub2()

	bus.Publish(Event{Notification: New(EventSystemUpdate, SeverityInfo, "start")})

	// Wait for delivery.
	time.Sleep(200 * time.Millisecond)

	if c := count1.Load(); c != 1 {
		t.Errorf("subscriber 1 count = %d, want 1", c)
	}
	if c := count2.Load(); c != 1 {
		t.Errorf("subscriber 2 count = %d, want 1", c)
	}
}

func TestEventBusUnsubscribe(t *testing.T) {
	bus := NewEventBus()
	var count atomic.Int32

	unsub := bus.Subscribe(SubscribeFilter{}, func(e Event) {
		count.Add(1)
	})

	bus.Publish(Event{Notification: New(EventSystemUpdate, SeverityInfo, "1")})
	time.Sleep(200 * time.Millisecond)

	unsub()

	bus.Publish(Event{Notification: New(EventRefreshError, SeverityError, "2")})
	time.Sleep(200 * time.Millisecond)

	if c := count.Load(); c != 1 {
		t.Errorf("count = %d after unsubscribe, want 1", c)
	}
}

func TestEventBusDoubleUnsubscribe(t *testing.T) {
	bus := NewEventBus()
	unsub := bus.Subscribe(SubscribeFilter{}, func(e Event) {})
	unsub()
	// Second call should not panic.
	unsub()
}

func TestEventBusPublishNoSubscribers(t *testing.T) {
	bus := NewEventBus()
	// Should not panic.
	bus.Publish(Event{Notification: New(EventSystemUpdate, SeverityInfo, "test")})
}

func TestEventBusSubscriberCount(t *testing.T) {
	bus := NewEventBus()
	if bus.SubscriberCount() != 0 {
		t.Errorf("initial count = %d, want 0", bus.SubscriberCount())
	}

	unsub1 := bus.Subscribe(SubscribeFilter{}, func(e Event) {})
	unsub2 := bus.Subscribe(SubscribeFilter{}, func(e Event) {})
	if bus.SubscriberCount() != 2 {
		t.Errorf("count after 2 subscribes = %d, want 2", bus.SubscriberCount())
	}

	unsub1()
	if bus.SubscriberCount() != 1 {
		t.Errorf("count after 1 unsubscribe = %d, want 1", bus.SubscriberCount())
	}

	unsub2()
	if bus.SubscriberCount() != 0 {
		t.Errorf("count after all unsubscribes = %d, want 0", bus.SubscriberCount())
	}
}

func TestEventBusOverflow(t *testing.T) {
	bus := NewEventBus()
	blocker := make(chan struct{})
	var deliveredCount atomic.Int32

	unsub := bus.Subscribe(SubscribeFilter{}, func(e Event) {
		<-blocker // Block until released.
		deliveredCount.Add(1)
	})
	defer unsub()

	// Fill the channel beyond capacity. The subscriber is blocked, so events
	// queue up. Events beyond the buffer should be dropped (oldest).
	for i := 0; i < defaultChannelSize+50; i++ {
		bus.Publish(Event{Notification: New(EventSystemUpdate, SeverityInfo, "overflow")})
	}

	// Release the blocker and let the subscriber drain.
	close(blocker)
	time.Sleep(500 * time.Millisecond)

	// We should have received approximately defaultChannelSize events
	// (some may have been dropped due to overflow).
	delivered := deliveredCount.Load()
	if delivered == 0 {
		t.Error("no events delivered after overflow")
	}
	if delivered > int32(defaultChannelSize+50) {
		t.Errorf("delivered %d events, more than sent", delivered)
	}
}

func TestEventBusConcurrency(t *testing.T) {
	// Validates concurrent publish/subscribe safety under the race detector.
	// Everything published fits in a subscriber's buffer, so nothing may be
	// dropped however the goroutines are scheduled; TestEventBusOverflow covers
	// dropping.
	bus := NewEventBus()
	var total atomic.Int64
	const subscribers = 5
	const publishers = 5
	const eventsPerPublisher = defaultChannelSize / publishers
	const want = subscribers * publishers * eventsPerPublisher

	delivered := make(chan struct{}, want)
	var unsubs []func()
	for i := 0; i < subscribers; i++ {
		unsub := bus.Subscribe(SubscribeFilter{}, func(e Event) {
			total.Add(1)
			delivered <- struct{}{}
		})
		unsubs = append(unsubs, unsub)
	}

	var wg sync.WaitGroup
	for i := 0; i < publishers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < eventsPerPublisher; j++ {
				bus.Publish(Event{Notification: New(EventSystemUpdate, SeverityInfo, "concurrent")})
			}
		}()
	}
	wg.Wait()

	timeout := time.After(10 * time.Second)
	for i := 0; i < want; i++ {
		select {
		case <-delivered:
		case <-timeout:
			t.Fatalf("total delivered = %d, want %d", total.Load(), want)
		}
	}
	for _, unsub := range unsubs {
		unsub()
	}
	if got := total.Load(); got != want {
		t.Errorf("total delivered = %d, want %d", got, want)
	}
}

func TestSubscribeFilterMatches(t *testing.T) {
	tests := []struct {
		name   string
		filter SubscribeFilter
		event  Event
		want   bool
	}{
		{
			name:   "empty filter matches everything",
			filter: SubscribeFilter{},
			event:  Event{Notification: New(EventRefreshComplete, SeverityInfo, "t")},
			want:   true,
		},
		{
			name:   "type filter matches",
			filter: SubscribeFilter{EventTypes: []EventType{EventRefreshComplete}},
			event:  Event{Notification: New(EventRefreshComplete, SeverityInfo, "t")},
			want:   true,
		},
		{
			name:   "type filter rejects",
			filter: SubscribeFilter{EventTypes: []EventType{EventRefreshComplete}},
			event:  Event{Notification: New(EventRefreshError, SeverityError, "t")},
			want:   false,
		},
		{
			name:   "category filter matches",
			filter: SubscribeFilter{Categories: []Category{CategoryRefresh}},
			event:  Event{Notification: New(EventRefreshError, SeverityError, "t")},
			want:   true,
		},
		{
			name:   "category filter rejects",
			filter: SubscribeFilter{Categories: []Category{CategorySecurity}},
			event:  Event{Notification: New(EventRefreshComplete, SeverityInfo, "t")},
			want:   false,
		},
		{
			name: "both filters must match",
			filter: SubscribeFilter{
				EventTypes: []EventType{EventSecurityScanComplete},
				Categories: []Category{CategorySecurity},
			},
			event: Event{Notification: New(EventSecurityScanComplete, SeverityInfo, "t")},
			want:  true,
		},
		{
			name: "type matches but category does not",
			filter: SubscribeFilter{
				EventTypes: []EventType{EventSecurityScanComplete},
				Categories: []Category{CategoryRefresh},
			},
			event: Event{Notification: New(EventSecurityScanComplete, SeverityInfo, "t")},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.matches(tt.event); got != tt.want {
				t.Errorf("matches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCategoryIn(t *testing.T) {
	tests := []struct {
		name       string
		category   Category
		categories []Category
		want       bool
	}{
		{
			name:       "empty slice does not match",
			category:   CategoryRefresh,
			categories: nil,
			want:       false,
		},
		{
			name:       "category present",
			category:   CategorySecurity,
			categories: []Category{CategoryRefresh, CategorySecurity},
			want:       true,
		},
		{
			name:       "category absent",
			category:   CategoryCommand,
			categories: []Category{CategoryRefresh, CategorySecurity},
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := categoryIn(tt.category, tt.categories); got != tt.want {
				t.Errorf("categoryIn() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Who unsubscribes may then remove what the handler writes to. A server that is
// closed relies on it: a handler that went on made its directory come back.
func TestEventBusUnsubscribeWaitsForTheHandler(t *testing.T) {
	bus := NewEventBus()
	started, goOn := make(chan struct{}), make(chan struct{})
	var handled atomic.Int32
	unsubscribe := bus.Subscribe(SubscribeFilter{}, func(Event) {
		if handled.Load() == 0 {
			close(started)
		}
		<-goOn
		handled.Add(1)
	})
	for range 2 {
		bus.Publish(Event{Notification: New(EventRefreshComplete, SeverityInfo, "test")})
	}
	<-started
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		unsubscribe()
	}()
	select {
	case <-returned:
		t.Fatal("it did not wait for the handler that runs")
	case <-time.After(50 * time.Millisecond):
	}
	close(goOn)
	<-returned
	// What was published before is handled too.
	if got := handled.Load(); got != 2 {
		t.Errorf("%d events were handled by then, want 2", got)
	}
}
