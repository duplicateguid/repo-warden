package notification

// PublishIfBus publishes an event to the bus if it is non-nil. This is a
// convenience for event sources that may not have a bus configured.
func PublishIfBus(bus *EventBus, n Notification) {
	if bus != nil {
		bus.Publish(Event{Notification: n})
	}
}
