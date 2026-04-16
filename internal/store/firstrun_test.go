package store

import (
	"path/filepath"
	"testing"
)

func TestIsFirstRunTrueWhenMarkerAbsent(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, ".first_run_complete")

	got, err := isFirstRunAt(marker)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Errorf("isFirstRunAt with no marker = false, want true")
	}
}

func TestMarkFirstRunCompleteCreatesMarker(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, ".first_run_complete")

	if err := markFirstRunCompleteAt(marker); err != nil {
		t.Fatalf("markFirstRunCompleteAt: %v", err)
	}

	got, err := isFirstRunAt(marker)
	if err != nil {
		t.Fatalf("isFirstRunAt: %v", err)
	}
	if got {
		t.Errorf("after marking, isFirstRunAt = true, want false")
	}
}

func TestIsFirstRunIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, ".first_run_complete")

	if err := markFirstRunCompleteAt(marker); err != nil {
		t.Fatalf("first mark: %v", err)
	}
	// Marking twice must not error — `vir watch` may crash and
	// retry, and we don't want that to fail.
	if err := markFirstRunCompleteAt(marker); err != nil {
		t.Fatalf("second mark: %v", err)
	}
}
