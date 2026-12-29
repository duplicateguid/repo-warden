package notification

// PublishIfBus publishes an event to the bus if it is non-nil. This is a
// convenience for event sources that may not have a bus configured.
func PublishIfBus(bus *EventBus, n Notification) {
	if bus != nil {
		bus.Publish(Event{Notification: n})
	}
}

// Unrestored says that a sync could not give all uncommitted changes back to a
// repository. detail names the stash that has them. It is an error, though the
// sync may have gone well: only the user can put things right.
func Unrestored(repoID, repoName, detail string) Notification {
	return New(EventRefreshUnrestored, SeverityError,
		"Uncommitted changes of "+repoName+" are in a stash",
		WithDetail(detail),
		WithRepoID(repoID),
	)
}
