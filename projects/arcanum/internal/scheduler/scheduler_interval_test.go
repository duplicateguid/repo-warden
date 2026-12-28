package scheduler

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestSetIntervalReschedules(t *testing.T) {
	const five = 5 * time.Minute
	tests := []struct {
		name        string
		start, next time.Duration
		at, total   time.Duration // when next is set, and how long it is watched
		want        []time.Duration
	}{
		{name: "off to on", start: 0, next: five, at: 10 * time.Minute, total: 22 * time.Minute,
			want: []time.Duration{15 * time.Minute, 20 * time.Minute}},
		{name: "on to off", start: five, next: 0, at: 7 * time.Minute, total: time.Hour,
			want: []time.Duration{five}},
		{name: "negative is off", start: five, next: -time.Minute, at: 4 * time.Minute, total: time.Hour},
		{name: "longer", start: five, next: 30 * time.Minute, at: 4 * time.Minute, total: 40 * time.Minute,
			want: []time.Duration{34 * time.Minute}},
		{name: "shorter does not wait out the old one", start: time.Hour, next: five, at: 10 * time.Minute, total: 22 * time.Minute,
			want: []time.Duration{15 * time.Minute, 20 * time.Minute}},
		{name: "unchanged keeps the timer", start: five, next: five, at: 4 * time.Minute, total: 12 * time.Minute,
			want: []time.Duration{five, 10 * time.Minute}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := New(nil, nil)
				var runs []time.Duration
				begun := time.Now()
				s.Start(t.Context(), tt.start, func() []string {
					runs = append(runs, time.Since(begun))
					return nil
				})

				time.Sleep(tt.at)
				s.SetInterval(tt.next)
				synctest.Wait()
				if got := s.IsRunning(); got != (tt.next > 0) {
					t.Errorf("IsRunning() = %v with interval %v", got, tt.next)
				}
				if got := s.Interval(); got != tt.next {
					t.Errorf("Interval() = %v, want %v", got, tt.next)
				}
				time.Sleep(tt.total - tt.at)
				<-s.Stop()

				if !slices.Equal(runs, tt.want) {
					t.Errorf("runs at %v, want %v", runs, tt.want)
				}
			})
		})
	}
}

// A change that is taken back before the loop has seen it is no change.
func TestSetIntervalTakenBackKeepsTheTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil, nil)
		var runs []time.Duration
		begun := time.Now()
		s.Start(t.Context(), 5*time.Minute, func() []string {
			runs = append(runs, time.Since(begun))
			return nil
		})
		time.Sleep(4 * time.Minute)
		s.mu.RLock()
		changed := s.run.changed
		s.mu.RUnlock()

		changed <- struct{}{}
		time.Sleep(2 * time.Minute)
		<-s.Stop()

		if want := []time.Duration{5 * time.Minute}; !slices.Equal(runs, want) {
			t.Errorf("runs at %v, want %v", runs, want)
		}
	})
}

// TestSetIntervalLeavesARunUnderWay changes the interval while the last step of
// a run is busy: the run goes on, and Stop still reaches it.
func TestSetIntervalLeavesARunUnderWay(t *testing.T) {
	tests := []struct {
		name string
		next time.Duration
	}{
		{name: "off", next: 0},
		{name: "shorter", next: time.Minute},
		{name: "longer", next: time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := New(nil, nil)
				// Every repository is excluded, so no git runs.
				s.SetExcludeFunc(func(string) bool { return true })
				release := make(chan struct{})
				var run context.Context
				runs := 0
				s.SetAfterSync(func(ctx context.Context, _, _ []string) {
					run, runs = ctx, runs+1
					<-release
				})
				s.Start(t.Context(), 5*time.Minute, func() []string { return []string{"/repo"} })
				time.Sleep(6 * time.Minute)
				synctest.Wait()

				s.SetInterval(tt.next)
				time.Sleep(2 * time.Hour)
				synctest.Wait()
				if run.Err() != nil || runs != 1 {
					t.Errorf("run ended with %v, %d runs; want the one run going on", run.Err(), runs)
				}

				ended := s.Stop()
				synctest.Wait()
				if run.Err() == nil {
					t.Error("Stop does not reach the run")
				}
				select {
				case <-ended:
					t.Error("ended before the run has")
				default:
				}
				close(release)
				<-ended
			})
		})
	}
}

func TestSetIntervalStartsNothingAfterStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(nil, nil)
		s.SetInterval(time.Minute) // never started
		if s.IsRunning() {
			t.Error("running without a Start")
		}
		s.Start(t.Context(), time.Minute, func() []string {
			t.Error("synced after Stop")
			return nil
		})
		<-s.Stop()

		s.SetInterval(time.Second)
		time.Sleep(time.Hour)

		if s.IsRunning() {
			t.Error("running after Stop")
		}
		<-s.Stop()
	})
}
