//go:build linux

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/security"
)

func (w *jobWorld) fixURL(rest string) string { return "/api/repos/" + w.id() + "/security/fix" + rest }

// scanned saves a scan with one CVE that can be fixed.
func (w *jobWorld) scanned() {
	w.t.Helper()
	if err := w.fixes.Save(&security.ScanResult{RepoID: w.id(), RepoPath: w.repo, Vulnerabilities: []security.Vulnerability{
		{CVE: worldCVE, Severity: security.SeverityHigh, Package: "dep", Installed: "1.0.0", FixedIn: "1.0.1"},
	}}); err != nil {
		w.t.Fatal(err)
	}
}

// waiting has the agent of a fix wait until the function that it returns is called.
func (w *jobWorld) waiting() (goOn func()) {
	w.t.Helper()
	if err := os.WriteFile(w.waits, nil, 0o600); err != nil {
		w.t.Fatal(err)
	}
	return func() { _ = os.Remove(w.waits) }
}

func (w *jobWorld) startFix(body, want string) {
	w.t.Helper()
	rr := w.do(http.MethodPost, w.fixURL(""), body)
	requireStatus(w.t, rr, http.StatusOK)
	if got := decode[map[string]string](w.t, rr)[jsonKeyStatus]; got != want {
		w.t.Errorf("status = %q, want %q", got, want)
	}
}

// fixJobs are the jobs of fixes, the newest first.
func (w *jobWorld) fixJobs() []jobs.Job {
	w.t.Helper()
	list, err := w.server().jobs.List(w.id())
	if err != nil {
		w.t.Fatal(err)
	}
	return list
}

func (w *jobWorld) fixState() security.FixJobState {
	w.t.Helper()
	rr := w.do(http.MethodGet, w.fixURL("/state"), "")
	requireStatus(w.t, rr, http.StatusOK)
	return decode[security.FixJobState](w.t, rr)
}

// hearFixes returns what the server says from now on about fixes.
func (w *jobWorld) hearFixes() <-chan notification.Notification {
	heard := make(chan notification.Notification, 8)
	w.t.Cleanup(w.server().EventBus().Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		if e.Notification.Type == notification.EventSecurityFixComplete || e.Notification.Type == notification.EventSecurityFixFailed {
			heard <- e.Notification
		}
	}))
	return heard
}

func TestFixRunsAsAJob(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	heard := w.hearFixes()
	goOn := w.waiting()
	w.startFix(`{"cves":["`+worldCVE+`"]}`, statusStarted)
	list := w.fixJobs()
	if len(list) != 1 || list[0].Kind != jobs.KindFix || list[0].Label != "Fix 1 CVE" {
		t.Fatalf("jobs = %+v", list)
	}
	// Another request finds the one that runs.
	w.startFix(`{}`, statusStarted)
	if list := w.fixJobs(); len(list) != 1 {
		t.Fatalf("jobs = %+v, want the one", list)
	}
	eventually(t, "the fix has not reached its agent", func() bool { return w.fixState().Step == 3 })
	if state := w.fixState(); state.JobID != list[0].ID || state.Status != security.FixFixing {
		t.Errorf("state = %+v", state)
	}
	time.AfterFunc(100*time.Millisecond, goOn)
	rr := w.do(http.MethodGet, w.fixURL("/status"), "")
	events := parseSSEResponse(t, rr.Body.String())
	last := events[len(events)-1]
	if last.Type != sseDone || last.Data[jsonKeyStatus] != string(security.FixDone) || last.Data["prURL"] != worldPRURL {
		t.Errorf("last event = %+v", last)
	}
	var steps, output int
	for _, event := range events {
		switch event.Type {
		case sseStep:
			steps++
		case sseOutput:
			if strings.Contains(fmt.Sprint(event.Data[jsonKeyLine]), "agent at work") {
				output++
			}
		}
	}
	if steps == 0 || output != 1 {
		t.Errorf("%d steps, and the line of the agent %d times: %+v", steps, output, events)
	}
	wantNoRecord(t, rr.Body.String())
	if got := next(t, heard); got.Type != notification.EventSecurityFixComplete || got.Metadata["prUrl"] != worldPRURL {
		t.Errorf("notification = %+v", got)
	}
	if state := w.fixState(); state.Status != security.FixDone || state.PRURL != worldPRURL {
		t.Errorf("state = %+v", state)
	}
	// Once it has ended the saved state is what is streamed.
	events = parseSSEResponse(t, w.do(http.MethodGet, w.fixURL("/status"), "").Body.String())
	if last := events[len(events)-1]; last.Type != sseDone || last.Data["prURL"] != worldPRURL {
		t.Errorf("last event = %+v", last)
	}
}

// A fix that waits for its turn has saved nothing yet. It can be cancelled all the
// same, and the page that follows it is told.
func TestFixThatWaitsForItsTurn(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	w.queue.hold()
	// That of an earlier fix is not shown for it.
	if err := w.fixes.SaveFixState(&security.FixJobState{RepoID: w.id(), Status: security.FixDone, PRURL: "old"}); err != nil {
		t.Fatal(err)
	}
	w.startFix(`{}`, statusStarted)
	id := w.fixJobs()[0].ID
	if state := w.fixState(); state.JobID != id || state.Status != security.FixCreatingWorktree || state.Step != 1 || state.PRURL != "" {
		t.Errorf("state = %+v", state)
	}
	followed := make(chan string, 1)
	go func() { followed <- w.do(http.MethodGet, w.fixURL("/status"), "").Body.String() }()
	rr := w.do(http.MethodPost, w.fixURL("/cancel"), "")
	requireStatus(t, rr, http.StatusOK)
	if !strings.Contains(rr.Body.String(), `"cancelled"`) {
		t.Errorf("answer = %s", rr.Body)
	}
	w.await(id, jobs.StateCancelled)
	select {
	case body := <-followed:
		events := parseSSEResponse(t, body)
		last := events[len(events)-1]
		// The page may have asked after the cancel, and then gets the saved one.
		if last.Type != sseDone || (last.Data[jsonKeyError] != security.ErrFixCancelled.Error() && last.Data["prURL"] != "old") {
			t.Errorf("last event = %+v", last)
		}
	case <-time.After(2 * famWait):
		t.Fatal("the stream did not end")
	}
	rr = w.do(http.MethodPost, w.fixURL("/cancel"), "")
	if !strings.Contains(rr.Body.String(), "no_active_fix") {
		t.Errorf("a second cancel = %s", rr.Body)
	}
}

func TestFixIsCancelledAndResumed(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	goOn := w.waiting()
	w.startFix(`{}`, statusStarted)
	first := w.fixJobs()[0].ID
	eventually(t, "the fix has not reached its agent", func() bool { return w.fixState().Step == 3 })
	requireStatus(t, w.do(http.MethodPost, w.fixURL("/cancel"), ""), http.StatusOK)
	w.await(first, jobs.StateCancelled)
	state := w.fixState()
	if state.Status != security.FixFailed || state.Error != security.ErrFixCancelled.Error() || state.WorktreePath == "" {
		t.Fatalf("state = %+v, want a fix to resume", state)
	}
	goOn()
	// It failed with a worktree, so it is resumed without being asked to.
	w.startFix(`{}`, "resumed")
	second := w.fixJobs()[0].ID
	if second == first {
		t.Fatal("no other job was made")
	}
	w.await(second, jobs.StateDone)
	if state := w.fixState(); state.PRURL != worldPRURL || state.JobID != second {
		t.Errorf("state = %+v", state)
	}
}

// Without pueue a fix runs in the daemon, whatever its mode.
func TestFixRunsInTheDaemonWithoutJobs(t *testing.T) {
	for name, body := range map[string]string{"start": `{}`, "resume": `{"resume":true}`, "restart": `{"restart":true}`} {
		t.Run(name, func(t *testing.T) {
			w := newJobWorld(t)
			w.scanned()
			w.queue.setBroken(true)
			want := statusStarted
			if name == "resume" {
				want = "resumed"
			}
			w.startFix(body, want)
			eventually(t, "the fix has not ended", func() bool { return w.fixState().Status.Ended() })
			if state := w.fixState(); state.PRURL != worldPRURL || state.JobID != "" || len(w.fixJobs()) != 0 {
				t.Errorf("state = %+v, jobs = %v", state, w.fixJobs())
			}
		})
	}
}

// A fix in the daemon that is not over keeps its worktree, also when jobs can run.
func TestFixWhoseLastRunIsStoppingStaysInTheDaemon(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	w.queue.setBroken(true)
	goOn := w.waiting()
	w.startFix(`{}`, statusStarted)
	eventually(t, "the fix has not reached its agent", func() bool { return w.fixState().Step == 3 })
	w.queue.setBroken(false)
	w.startFix(`{}`, statusStarted)
	if list := w.fixJobs(); len(list) != 0 {
		t.Errorf("jobs = %+v, want none beside the run in the daemon", list)
	}
	goOn()
	eventually(t, "the fix has not ended", func() bool { return w.fixState().Status.Ended() })
}

func TestTooManyFixes(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	w.stop()
	for i := range jobs.MaxFixes {
		w.create(jobs.Job{Kind: jobs.KindFix, State: jobs.StateQueued, RepoID: fmt.Sprint(i)})
	}
	w.start()
	rr := w.do(http.MethodPost, w.fixURL(""), `{}`)
	requireStatus(t, rr, http.StatusTooManyRequests)
	if !strings.Contains(rr.Body.String(), fmt.Sprintf(errTooManyFixesFmt, jobs.MaxFixes)) {
		t.Errorf("answer = %s", rr.Body)
	}
}

// The record of a fix says what became of its job, if the process of the job could
// not: with the output that it printed.
func TestFixOfAJobThatEndedWithoutAWord(t *testing.T) {
	for state, want := range map[jobs.State]string{
		jobs.StateInterrupted: security.ErrFixInterrupted.Error(),
		jobs.StateCancelled:   security.ErrFixCancelled.Error(),
		jobs.StateFailed:      "the job failed; its output says why",
		jobs.StateDone:        security.ErrFixInterrupted.Error(),
		"":                    security.ErrFixInterrupted.Error(), // its record is gone
	} {
		t.Run("job "+string(state), func(t *testing.T) {
			w := newJobWorld(t)
			w.stop()
			id := "gone"
			if state == "" {
				w.start() // or it takes the fix for one of an earlier daemon
			} else {
				id = w.create(jobs.Job{Kind: jobs.KindFix, State: state, RepoID: w.id(), FinishedAt: time.Now()})
				w.queue.prints(t, id, "printed since\n")
			}
			if err := w.fixes.SaveFixState(&security.FixJobState{
				RepoID: w.id(), Status: security.FixFixing, Step: 3, JobID: id, Output: []string{"before", "stale"}, OutputBefore: 1,
			}); err != nil {
				t.Fatal(err)
			}
			if state != "" {
				w.start()
			}
			got := w.fixState()
			if got.Status != security.FixFailed || got.Error != want || got.Output[0] != "before" {
				t.Errorf("state = %+v, want it to have failed: %s", got, want)
			}
			if state != "" && got.Output[1] != "printed since" {
				t.Errorf("output = %q, want what the job printed", got.Output)
			}
		})
	}
}

// Of a fix that goes on, the output of the run before comes first, and each step
// once.
func TestFixFollowerSendsWhatTheOutputLacks(t *testing.T) {
	rr := httptest.NewRecorder()
	f := &fixFollower{w: rr, flusher: rr}
	state := &security.FixJobState{Status: security.FixFixing, Step: 3, Output: []string{"before", "now"}, OutputBefore: 1}
	f.sendState(state)
	f.sendState(state)
	state.Step = 4
	f.sendState(state)
	events := parseSSEResponse(t, rr.Body.String())
	if len(events) != 3 || events[0].Data[jsonKeyLine] != "before" || events[1].Data["step"] != 3.0 || events[2].Data["step"] != 4.0 {
		t.Errorf("events = %+v", events)
	}
}

func TestClearingAFixEndsItsJob(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	w.waiting()
	w.startFix(`{}`, statusStarted)
	id := w.fixJobs()[0].ID
	eventually(t, "the fix has not reached its agent", func() bool { return w.fixState().Step == 3 })
	worktree := w.fixState().WorktreePath
	requireStatus(t, w.do(http.MethodDelete, w.fixURL("-state"), ""), http.StatusOK)
	w.await(id, jobs.StateCancelled)
	if _, err := os.Stat(worktree); worktree == "" || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the worktree %q is left: %v", worktree, err)
	}
	if state := w.fixState(); state.Status != security.FixIdle {
		t.Errorf("state = %+v, want none", state)
	}
}

func TestEndOfAFixIsPublished(t *testing.T) {
	w := newJobWorld(t)
	heard := w.hearFixes()
	if err := w.fixes.SaveFixState(&security.FixJobState{RepoID: w.id(), Status: security.FixFailed, JobID: "said", Error: "no agent"}); err != nil {
		t.Fatal(err)
	}
	job := func(id string, state jobs.State, fix *jobs.Fix) jobs.Job {
		return jobs.Job{ID: id, Kind: jobs.KindFix, State: state, RepoID: w.id(), Fix: fix}
	}
	for _, tt := range []struct {
		job     jobs.Job
		event   notification.EventType
		message string
	}{
		{job("a", jobs.StateDone, &jobs.Fix{PRURL: worldPRURL}), notification.EventSecurityFixComplete, worldPRURL},
		{job("b", jobs.StateDone, nil), notification.EventSecurityFixComplete, ""},
		{job("said", jobs.StateFailed, nil), notification.EventSecurityFixFailed, "no agent"},
		{job("c", jobs.StateInterrupted, nil), notification.EventSecurityFixFailed, security.ErrFixInterrupted.Error()},
	} {
		w.server().publishJobEnded(tt.job)
		got := next(t, heard)
		text, err := json.Marshal(got)
		if err != nil || got.Type != tt.event || !strings.Contains(string(text), tt.message) {
			t.Errorf("notification = %s, want %s with %q", text, tt.event, tt.message)
		}
	}
	// The user asked for that.
	w.server().publishJobEnded(job("d", jobs.StateCancelled, nil))
	w.server().publishJobEnded(job("a", jobs.StateDone, nil))
	if got := next(t, heard); got.Type != notification.EventSecurityFixComplete {
		t.Errorf("a cancelled fix was announced: %+v", got)
	}
}

// The request of a page is the only thing that starts a fix.
func TestJ8_AFixIsStartedByHand(t *testing.T) {
	for what, tt := range map[string]struct {
		pattern *regexp.Regexp
		file    string
	}{
		"makes the job of a fix": {regexp.MustCompile(`Kind:\s+(jobs\.)?KindFix\b`), "fix_jobs.go"},
		"starts a fix":           {regexp.MustCompile(`\.startFix\(`), "security_handlers.go"},
		"handles the request":    {regexp.MustCompile(`\.handleTriggerSecurityFix\b`), "routes.go"},
	} {
		var found []string
		for _, dir := range []string{".", "../jobs", "../../cmd"} {
			files, err := filepath.Glob(filepath.Join(dir, "*.go"))
			if err != nil || len(files) == 0 {
				t.Fatalf("%s = %v, %v", dir, files, err)
			}
			for _, file := range files {
				if strings.HasSuffix(file, "_test.go") {
					continue
				}
				data, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				for range tt.pattern.FindAll(data, -1) {
					found = append(found, file)
				}
			}
		}
		if !slices.Equal(found, []string{tt.file}) {
			t.Errorf("%s: %q, want once, in %s", what, found, tt.file)
		}
	}
}

func TestFixLabel(t *testing.T) {
	for count, want := range map[int]string{0: "Fix CVEs", 1: "Fix 1 CVE", 3: "Fix 3 CVEs"} {
		if got := fixLabel(count); got != want {
			t.Errorf("fixLabel(%d) = %q, want %q", count, got, want)
		}
	}
}

func TestFixesWhenTheJobsCannotBeRead(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	if err := os.Chmod(w.jobsDir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(w.jobsDir, 0o700) }) //nolint:gosec // it is a directory
	if _, err := os.ReadDir(w.jobsDir); err == nil {
		t.Skip("this user can read everything")
	}
	requireStatus(t, w.do(http.MethodPost, w.fixURL(""), `{}`), http.StatusInternalServerError)
	requireStatus(t, w.do(http.MethodPost, w.fixURL("/cancel"), ""), http.StatusInternalServerError)
	if state := w.fixState(); state.Status != security.FixIdle {
		t.Errorf("state = %+v", state)
	}
}

// flushHook calls flushed each time that something is sent.
type flushHook struct {
	*httptest.ResponseRecorder
	flushed func()
}

func (h flushHook) Flush() {
	h.ResponseRecorder.Flush()
	h.flushed()
}

func TestStreamOfAFixEndsWithItsClient(t *testing.T) {
	w := newJobWorld(t)
	w.scanned()
	w.queue.hold()
	w.startFix(`{}`, statusStarted)
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	rr := httptest.NewRecorder()
	began := sync.OnceFunc(func() { time.AfterFunc(50*time.Millisecond, leave) })
	w.server().Handler().ServeHTTP(flushHook{rr, began}, newLocalRequest(http.MethodGet, w.fixURL("/status"), nil).WithContext(ctx))
	if !rr.Flushed || rr.Code != http.StatusOK || rr.Header().Get(headerContentType) != "text/event-stream" {
		t.Errorf("answer = %d %v, want a stream that began", rr.Code, rr.Header())
	}
	// Without a last event the client asks again.
	if strings.Contains(rr.Body.String(), sseDone) {
		t.Errorf("stream = %s", rr.Body)
	}
}
