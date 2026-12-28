package plugin

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// A holding directory sits in the plugin root while one plugin is installed or
// updated. It has no manifest, so discovery ignores it. Its contents say how far
// the operation got: "previous" or "fresh" mean it did not finish.
const (
	holdingPrefix = ".update-"
	holdingSep    = "~" // not allowed in a plugin name
	stagedName    = "staged"
	previousName  = "previous"
	failedName    = "failed"
	doneName      = "done"
	freshName     = "fresh"
)

func holdingNamePrefix(destDir string) string {
	return holdingPrefix + filepath.Base(destDir) + holdingSep
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// swapIn installs staged at destDir. The new copy is assembled and checked
// beside destDir first, and whatever was there is restored if anything fails.
func swapIn(ctx context.Context, kind pluginKind, destDir string, staged *stagedPlugin, a activation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	holding, err := os.MkdirTemp(filepath.Dir(destDir), holdingNamePrefix(destDir)+"*")
	if err != nil {
		return fmt.Errorf(errFmtCreatingTempDir, err)
	}
	release, err := lockDir(holding)
	if err != nil {
		discard(holding)
		return fmt.Errorf("locking %s: %w", holding, err)
	}
	defer release()

	next := filepath.Join(holding, stagedName)
	if err := prepareSwap(holding, next, destDir, staged); err != nil {
		discard(holding)
		return err
	}

	err = osRename(next, destDir)
	if err == nil {
		err = activate(ctx, kind, destDir, a)
	}
	if err != nil {
		return rollback(holding, destDir, err)
	}
	commit(holding)
	return nil
}

// prepareSwap places the new copy at next and sets the installed one aside.
func prepareSwap(holding, next, destDir string, staged *stagedPlugin) error {
	if err := staged.place(next); err != nil {
		return fmt.Errorf("staging plugin for %s: %w", destDir, err)
	}
	if err := checkTreeSymlinks(next); err != nil {
		return fmt.Errorf("invalid plugin source: %w", err)
	}
	if !pathExists(destDir) {
		return os.WriteFile(filepath.Join(holding, freshName), nil, manifestFileMode)
	}
	if err := osRename(destDir, filepath.Join(holding, previousName)); err != nil {
		return fmt.Errorf("setting aside old plugin: %w", err)
	}
	return nil
}

// restore puts destDir back to how it was before the operation. The failed copy
// is renamed away rather than deleted, because deleting it can fail.
func restore(holding, destDir string) error {
	if pathExists(destDir) {
		failed := filepath.Join(holding, failedName)
		_ = osRemoveAll(failed)
		if err := osRename(destDir, failed); err != nil {
			return err
		}
	}
	previous := filepath.Join(holding, previousName)
	if pathExists(previous) {
		return osRename(previous, destDir)
	}
	return removeIfExists(filepath.Join(holding, freshName))
}

func removeIfExists(path string) error {
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func restoreError(holding, destDir string, err error) error {
	return fmt.Errorf("restoring %s failed, the files are kept in %s: %w", destDir, holding, err)
}

func rollback(holding, destDir string, cause error) error {
	if err := restore(holding, destDir); err != nil {
		return errors.Join(cause, restoreError(holding, destDir, err))
	}
	discard(holding)
	return cause
}

// commit marks the operation finished before deleting anything, so that an
// interrupted clean-up is never mistaken for an interrupted update.
func commit(holding string) {
	previous := filepath.Join(holding, previousName)
	var err error
	if pathExists(previous) {
		err = osRename(previous, filepath.Join(holding, doneName))
	} else {
		err = removeIfExists(filepath.Join(holding, freshName))
	}
	if err != nil {
		logWarnFn("could not finish plugin clean-up", "dir", holding, "err", err)
		return
	}
	discard(holding)
}

func discard(holding string) {
	if err := osRemoveAll(holding); err != nil {
		logWarnFn("could not remove temporary plugin directory", "dir", holding, "err", err)
	}
}

// recoverPlugin finishes off any install or update of destDir that was
// interrupted, restoring the copy it had set aside.
func recoverPlugin(destDir string) error {
	root := filepath.Dir(destDir)
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading plugin directory: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), holdingNamePrefix(destDir)) {
			continue
		}
		if err := recoverHolding(filepath.Join(root, entry.Name()), destDir); err != nil {
			return err
		}
	}
	return nil
}

func recoverHolding(holding, destDir string) error {
	release, err := lockDir(holding)
	if err != nil {
		return fmt.Errorf("another install or update of %s is in progress: %w", filepath.Base(destDir), err)
	}
	defer release()

	if pathExists(filepath.Join(holding, previousName)) || pathExists(filepath.Join(holding, freshName)) {
		logWarnFn("recovering from an interrupted install or update", logKeyPlugin, filepath.Base(destDir))
		if err := restore(holding, destDir); err != nil {
			return restoreError(holding, destDir, err)
		}
	}
	discard(holding)
	return nil
}
