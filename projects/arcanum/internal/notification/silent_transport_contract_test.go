package notification

import "testing"

// TestSilentSignalsSurviveEveryPreferenceOff is the contention test for live
// refresh with notifications switched off.
//
// It stacks the switches that could plausibly suppress the signal — master
// toggle and category disabled — and requires delivery anyway.
//
// Switching notifications off must not break live refresh: a transport signal was never audible, so it cannot be muted. Under
// ADR 011 the hub consults no preferences at all, so the master toggle cannot
// reach it — a stronger guarantee than the explicit bypass the channel model
// used. But it is a guarantee by ABSENCE, which holds only until somebody
// decides the socket should be preference-gated. This test is what makes that
// decision go red instead of shipping.
//
// Verified by mutation: adding a ShouldDeliver check to Hub.SubscribeToBus
// fails every subtest below.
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
			// The LIVE path: server.go wires SubscribeToBusWithPreferences, so a
			// test using the bare SubscribeToBus wrapper would exercise the
			// prefs==nil branch that nothing in production reaches — green while
			// the real path broke. A first draft of this test did exactly that.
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
