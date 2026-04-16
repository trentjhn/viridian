package store

import (
	"errors"
	"os"
	"path/filepath"
)

// firstRunMarker is the filename whose presence indicates that
// the user has run `vir watch` at least once. We use a marker
// file rather than a config flag so it survives `rm -rf
// ~/.config/...` without requiring user intervention.
const firstRunMarker = ".first_run_complete"

// IsFirstRun reports whether this is the first invocation of
// `vir watch` on this machine. Errors (permission, etc.) are
// reported as a non-first-run so we never block startup on a
// filesystem hiccup — degrading gracefully matters more than
// always showing the showcase.
func IsFirstRun() bool {
	path, err := markerPath()
	if err != nil {
		return false
	}
	first, err := isFirstRunAt(path)
	if err != nil {
		return false
	}
	return first
}

// MarkFirstRunComplete records that the first-run experience has
// been shown. Called by `vir watch` after the animation completes.
func MarkFirstRunComplete() error {
	path, err := markerPath()
	if err != nil {
		return err
	}
	return markFirstRunCompleteAt(path)
}

// markerPath returns the marker location, derived from the same
// data directory as session.db. Reusing DBPath() is intentional —
// it keeps the data-dir layout in one place.
func markerPath() (string, error) {
	dbPath, err := DBPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dbPath), firstRunMarker), nil
}

// isFirstRunAt is the testable core: marker absent → first run.
func isFirstRunAt(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	return false, err
}

// markFirstRunCompleteAt is the testable core: ensures the parent
// directory exists, then touches the marker file. Idempotent.
func markFirstRunCompleteAt(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}
