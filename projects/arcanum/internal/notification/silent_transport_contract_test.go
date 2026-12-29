package notification

import "testing"

// TestSilentSignalsSurviveEveryPreferenceOff checks that live refresh goes on
// with notifications switched off: a silent signal is transport, so no preference
// may stop it (ADR 011). It turns off both the master toggle and the category.
// It fails when the hub asks ShouldDeliver whether to broadcast.
func TestSilentSignalsSurviveEveryPreferenceOff(t *testing.T) {
	everythingOff := func() Preferences {
		p := DefaultPreferences()
		p.Enabled = false
		cp := p.Categories[CategoryRefresh]
		cp.Enabled = false
		p.Categories[CategoryRefresh] = cp
		return p
	}

	for _, et := range []EventType{EventPRRefreshComplete, EventEcosystemComplete} {
		t.Run(string(et), func(t *testing.T) {
			prefs := everythingOff()

			// Stated first so the test documents WHY the delivery below is not a
			// contradiction: the preference model would suppress this event, and
			// the socket is simply not asking it.
			n := New(et, SeverityInfo, "signal", AsSilent())
			if prefs.ShouldDeliver(n) {
				t.Fatal("precondition: expected the preference model to reject this event, so delivery proves the socket ignores it")
			}

			hub := NewHub()
			client := &Client{send: make(chan []byte, 4), hub: hub}
			hub.clients[client] = true
			store := NewStore(t.TempDir())

			bus := NewEventBus()
			// The live path is SubscribeToBusWithPreferences, which server.go wires
			// up. SubscribeToBus has no preferences, so a test through it would
			// prove nothing.
			unsubHub := hub.SubscribeToBusWithPreferences(bus, func() Preferences { return prefs })
			unsubStore := store.SubscribeToBus(bus)
			bus.Publish(Event{Notification: n})
			unsubHub()
			unsubStore()

			if len(client.send) == 0 {
				t.Error("silent signal was not delivered with every preference off: live refresh is broken")
			}

			// Still transport, not history — the other half of the contract.
			items, _, err := store.List(ListFilter{Limit: 10})
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if len(items) != 0 {
				t.Errorf("persisted %d silent signals, want 0: transport is not history", len(items))
			}
		})
	}
}
