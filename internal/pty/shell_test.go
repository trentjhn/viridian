package pty

import (
	"testing"
	"time"
)

func TestShellStartAndClose(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	term := NewTerminal(80, 24)
	shell, err := Start(80, 24, term)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Write echo command.
	_, err = shell.Write([]byte("echo viridian-test\n"))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}

	// Wait for output.
	select {
	case <-shell.Output():
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for shell output")
	}

	// Verify terminal has content.
	content := term.Render(80, 24, true)
	if content == "" {
		t.Error("terminal render returned empty string")
	}

	// Clean close.
	if err := shell.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

func TestShellResize(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	term := NewTerminal(80, 24)
	shell, err := Start(80, 24, term)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer shell.Close()

	if err := shell.Resize(120, 40); err != nil {
		t.Errorf("Resize: %v", err)
	}
	term.Resize(120, 40)
}

func TestShellDoubleClose(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}

	term := NewTerminal(80, 24)
	shell, err := Start(80, 24, term)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	// First close should succeed.
	if err := shell.Close(); err != nil {
		t.Errorf("first Close: %v", err)
	}

	// Second close should not panic.
	if err := shell.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}
