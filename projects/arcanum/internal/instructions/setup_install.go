package instructions

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	// installTimeout bounds one install, all its steps together.
	installTimeout = 5 * time.Minute
	// previewTimeout bounds one dry run.
	previewTimeout = time.Minute
	// previewLife is how long the user has to confirm a preview.
	previewLife = 10 * time.Minute
	// installWaitDelay is how long an installer that was asked to stop has to
	// clean up before it is killed.
	installWaitDelay = 5 * time.Second

	maxInstallLines = 200
	maxInstallLine  = 4 << 10
	// lineCutMark ends a line of which the rest is not shown.
	lineCutMark = " [cut]"
)

var (
	// ErrSetupBusy says that another preview or install is running.
	ErrSetupBusy = errors.New("another part of the setup is being installed or previewed")
	// ErrNotPreviewed says that the user has not seen what would be run.
	ErrNotPreviewed = errors.New("not started: preview this install again, since the last preview is used, too old or out of date")
	// ErrSetupStopping says that the host starts nothing more.
	ErrSetupStopping = errors.New("not started: Arcanum is stopping or restarting")

	errInstallCancelled = errors.New("cancelled by user")
	errPreviewOutdated  = errors.New("nothing was installed: what it would do has changed since the preview")
	errDryRunCut        = errors.New("the dry run left something running, so not all it printed was read")
)

// SetupInstallState is how far an install has got.
type SetupInstallState string

const (
	// SetupIdle is a part that was not installed since the server started.
	SetupIdle SetupInstallState = "idle"
	// SetupRunning lasts until the instructions report has been built again.
	SetupRunning SetupInstallState = "running"
	// SetupSucceeded is an install after which the part was found.
	SetupSucceeded SetupInstallState = "succeeded"
	// SetupFailed is one that ended with an error, took too long or did not
	// leave the part installed.
	SetupFailed SetupInstallState = "failed"
	// SetupStopped is one that was cancelled, or cut off by a stop of the
	// server. What it had done by then stays.
	SetupStopped SetupInstallState = "stopped"
)

// SetupPreview is what an install of a part would do, for the user to confirm.
type SetupPreview struct {
	ID string `json:"id"`
	// Commands are what would be run, in order. They are for reading only. There
	// are none for a part that is only to be started.
	Commands []string `json:"commands"`
	// Script is the file of a tracked repository that the commands run, to be
	// shown to the user. Empty when they run none.
	Script string `json:"script"`
	// Output is the end of what a dry run printed. When lines before it are left
	// out, the first one says how many. Empty when the part has no dry run.
	Output []string `json:"output"`
	// Error is why the dry run failed or was refused. The part cannot be installed then.
	Error string `json:"error"`
}

// SetupInstall is the last install of a part.
type SetupInstall struct {
	ID    string            `json:"id"`
	State SetupInstallState `json:"state"`
	// Output is the end of what the commands printed.
	Output []string `json:"output"`
	// Error is why the state is failed or stopped.
	Error string `json:"error"`
}

// SetupHost is what an install needs of the process it runs in.
type SetupHost struct {
	// Context ends when the process is stopped.
	Context context.Context
	// Go runs fn in the background, or reports that nothing is started any more.
	Go func(fn func()) bool
	// Hold keeps the repository at path from being synced until release.
	Hold func(ctx context.Context, path string) (release func(), err error)
	// Rebuild has the instructions report built again, and waits for it.
	Rebuild func(ctx context.Context)
}

// SetupInstaller installs parts of the setup, one at a time, each after a
// preview that the user confirms by asking for the install.
type SetupInstaller struct {
	timeout, previewTimeout, waitDelay time.Duration
	now                                func() time.Time

	mu sync.Mutex
	// busy is set while a preview or an install runs.
	busy     bool
	previews map[string]shownPreview
	installs map[string]*setupJob
}

// shownPreview is what the user was shown of a part.
type shownPreview struct {
	plan *setupPlan
	// digest is of the script, and printed of all that its dry run printed.
	digest, printed [sha256.Size]byte
	// output is the part of it that was shown.
	output []string
	at     time.Time
}

// setupJob is an install. The mutex of the SetupInstaller guards it.
type setupJob struct {
	SetupInstall
	cancel context.CancelCauseFunc
	// ended is set once the commands have, and there is nothing left to cancel.
	ended bool
}

// NewSetupInstaller returns a SetupInstaller that has installed nothing.
func NewSetupInstaller() *SetupInstaller {
	return &SetupInstaller{
		timeout: installTimeout, previewTimeout: previewTimeout, waitDelay: installWaitDelay, now: time.Now,
		previews: map[string]shownPreview{}, installs: map[string]*setupJob{},
	}
}

// Preview says what an install of the part with the id would do. The next
// Install of the part has to do just that. For a part with a dry run it runs the
// checkout's script with --dry-run, so it changes nothing only as far as the
// script honours that.
func (i *SetupInstaller) Preview(ctx context.Context, opts SetupOptions, id string) (SetupPreview, error) {
	part, err := opts.withSetupDefaults().installablePart(ctx, id)
	if err != nil {
		return SetupPreview{}, err
	}
	if !i.take(id) {
		return SetupPreview{}, ErrSetupBusy
	}
	shown, err := i.look(ctx, part.plan)

	i.mu.Lock()
	defer i.mu.Unlock()
	i.busy = false
	preview := SetupPreview{ID: id, Commands: part.plan.commandLines(), Script: part.plan.script, Output: shown.output}
	if err != nil {
		preview.Error = err.Error()
		return preview, nil
	}
	i.previews[id] = shown
	return preview, nil
}

// take marks the installer as busy and forgets the last preview of the part. It
// fails when the installer is busy already.
func (i *SetupInstaller) take(id string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.busy {
		return false
	}
	i.busy = true
	delete(i.previews, id)
	return true
}

// look does the dry run of a plan, if it has one. The output is returned with an
// error too.
func (i *SetupInstaller) look(ctx context.Context, plan *setupPlan) (shownPreview, error) {
	shown := shownPreview{plan: plan, output: []string{}, at: i.now()}
	var err error
	// Before the dry run, so that a script changed after that is noticed.
	if shown.digest, err = plan.digest(); err != nil || plan.dryRun == nil {
		return shown, err
	}
	bounded, cancel := context.WithTimeout(ctx, i.previewTimeout)
	defer cancel()
	output := newDryRunOutput()
	cut, err := i.runStep(bounded, plan, plan.dryRun, output)
	shown.output = output.shown()
	if err != nil {
		return shown, boundedexec.StoppedAfter(ctx, i.previewTimeout, err)
	}
	if cut {
		return shown, errDryRunCut
	}
	shown.printed, err = output.digest()
	return shown, err
}

// Install starts the install that the last preview of the part showed. It does
// not wait for it: see Status.
func (i *SetupInstaller) Install(host SetupHost, opts SetupOptions, id string) (SetupInstall, error) {
	opts = opts.withSetupDefaults()
	part, err := opts.installablePart(host.Context, id)
	if err != nil {
		return SetupInstall{}, err
	}

	i.mu.Lock()
	defer i.mu.Unlock()
	if i.busy {
		return SetupInstall{}, ErrSetupBusy
	}
	shown, ok := i.previews[id]
	if !ok || i.now().Sub(shown.at) > previewLife || !shown.plan.sameAs(part.plan) {
		return SetupInstall{}, ErrNotPreviewed
	}
	ctx, cancel := context.WithCancelCause(host.Context)
	job := &setupJob{SetupInstall: SetupInstall{ID: id, State: SetupRunning, Output: []string{}}, cancel: cancel}
	started := host.Go(func() {
		defer cancel(nil)
		err := i.install(ctx, host, job, shown)
		i.finish(ctx, host, opts, job, err)
	})
	if !started {
		cancel(nil)
		return SetupInstall{}, ErrSetupStopping
	}
	i.busy = true
	delete(i.previews, id)
	i.installs[id] = job
	return job.snapshot(), nil
}

// install runs the steps that were shown, unless they would now do something
// else.
func (i *SetupInstaller) install(ctx context.Context, host SetupHost, job *setupJob, shown shownPreview) error {
	bounded, cancel := context.WithTimeout(ctx, i.timeout)
	defer cancel()
	plan := shown.plan
	if plan.checkout != "" {
		// A sync could change the script after it was compared.
		release, err := host.Hold(bounded, plan.checkout)
		if err != nil {
			return fmt.Errorf("holding %s: %w", plan.checkout, err)
		}
		defer release()
	}
	if err := i.confirm(bounded, shown); err != nil {
		return err
	}
	if plan.start != nil {
		return plan.start(bounded)
	}
	for _, step := range plan.steps {
		output := boundedexec.NewLineWriter(maxInstallLine, func(line string) {
			i.mu.Lock()
			defer i.mu.Unlock()
			job.Output = appendLine(job.Output, line)
		})
		// A step that leaves something running has still done its work.
		_, err := i.runStep(bounded, plan, step, output)
		output.Flush()
		if err != nil {
			return boundedexec.StoppedAfter(ctx, i.timeout, err)
		}
	}
	return nil
}

// confirm fails unless the script is the one that was previewed and its dry run
// still prints the same, to the last byte and not only in what was shown. The
// script is compared before the dry run, so that one that was not previewed is
// not run at all, and after it, so that one replaced while it ran is not
// installed with.
func (i *SetupInstaller) confirm(ctx context.Context, shown shownPreview) error {
	if err := shown.sameScript(); err != nil {
		return err
	}
	again, err := i.look(ctx, shown.plan)
	if err != nil {
		return err
	}
	if again.printed != shown.printed {
		return errPreviewOutdated
	}
	return shown.sameScript()
}

// sameScript fails unless the script is still the one that was previewed.
func (p shownPreview) sameScript() error {
	digest, err := p.plan.digest()
	if err != nil {
		return err
	}
	if digest != p.digest {
		return errPreviewOutdated
	}
	return nil
}

// runStep runs one command to its end, with nothing left behind. cut is set
// when the command left something running, so that output may not have got all
// that was printed.
func (i *SetupInstaller) runStep(ctx context.Context, plan *setupPlan, step []string, output io.Writer) (cut bool, err error) {
	cmd := boundedexec.Command(ctx, step[0], step[1:]...).TerminateFirst().EndGroup()
	cmd.Dir, cmd.Env, cmd.WaitDelay = plan.dir, plan.env, i.waitDelay
	cmd.Stdout = output
	cmd.Stderr = output // the same writer, so that os/exec gives both one pipe
	if err := cmd.Run(); err != nil {
		return false, fmt.Errorf("%s: %w", filepath.Base(step[0]), err)
	}
	return cmd.OutputCut(), nil
}

// finish looks for the part again, has the report built again and then sets how
// the install ended. The report comes first, so that who sees the end of the
// install finds the report that follows it. It is built also after a failure,
// since some steps may have been done.
func (i *SetupInstaller) finish(ctx context.Context, host SetupHost, opts SetupOptions, job *setupJob, err error) {
	i.mu.Lock()
	job.ended = true
	stopped := context.Cause(ctx)
	i.mu.Unlock()

	state, err := opts.outcome(host.Context, job.ID, stopped, err)
	host.Rebuild(host.Context)

	i.mu.Lock()
	defer i.mu.Unlock()
	job.State = state
	if err != nil {
		job.Error = err.Error()
	}
	i.busy = false
}

// outcome is how an install ended: stopped is why its context ended, if it did,
// and err what its commands returned. A stop that came once the part was in place
// stopped nothing that matters. The parts that are installable are looked for
// without running anything, so ctx may have ended.
func (o SetupOptions) outcome(ctx context.Context, id string, stopped, err error) (SetupInstallState, error) {
	if stopped == nil && err != nil {
		return SetupFailed, err
	}
	missing := o.stillMissing(ctx, id)
	switch {
	case missing == nil:
		return SetupSucceeded, nil
	case stopped != nil:
		return SetupStopped, stopped
	default:
		return SetupFailed, missing
	}
}

// stillMissing is an error if the part with the id is not there after all.
func (o SetupOptions) stillMissing(ctx context.Context, id string) error {
	for _, check := range setupChecks {
		if check.id != id {
			continue
		}
		if part := check.look(ctx, o); part.State == SetupMissing {
			return fmt.Errorf("the installer reported no error, but %s is still missing: %s", part.Name, part.Detail)
		}
	}
	return nil
}

// Status returns the last install of the part with the id.
func (i *SetupInstaller) Status(id string) (SetupInstall, error) {
	if !slices.ContainsFunc(setupChecks, func(check setupCheck) bool { return check.id == id }) {
		return SetupInstall{}, ErrNoSetupPart
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if job := i.installs[id]; job != nil {
		return job.snapshot(), nil
	}
	return SetupInstall{ID: id, State: SetupIdle, Output: []string{}}, nil
}

// Cancel stops the install of the part with the id, and reports whether there
// was one to stop. It does not wait for it to end.
func (i *SetupInstaller) Cancel(id string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	job := i.installs[id]
	if job == nil || job.ended {
		return false
	}
	job.cancel(errInstallCancelled)
	return true
}

// snapshot returns a copy that shares no slice with the job.
func (j *setupJob) snapshot() SetupInstall {
	install := j.SetupInstall
	install.Output = slices.Clone(install.Output)
	return install
}

// appendLine keeps the last maxInstallLines lines, each cut to maxInstallLine
// bytes and marked when it is.
func appendLine(lines []string, line string) []string {
	if len(line) > maxInstallLine {
		// A copy, so that the rest of the line is not held on to, and without
		// the part of a rune that the cut may have left.
		line = strings.ToValidUTF8(line[:maxInstallLine], "") + lineCutMark
	}
	lines = append(lines, line)
	return lines[max(0, len(lines)-maxInstallLines):]
}
