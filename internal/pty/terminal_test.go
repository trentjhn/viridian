package pty

import (
	"testing"
)

func TestCaptureBuffer(t *testing.T) {
	term := NewTerminal(80, 14)

	// Write some bytes
	data := []byte("hello world\r\n")
	_, err := term.Write(data)
	if err != nil {
		t.Fatalf("Write: %v", err)
	}

	term.mu.Lock()
	captured := len(term.capture)
	term.mu.Unlock()

	if captured != len(data) {
		t.Errorf("capture buffer: got %d bytes, want %d", captured, len(data))
	}
}

func TestCaptureBufferAccumulates(t *testing.T) {
	term := NewTerminal(80, 14)

	term.Write([]byte("line one\r\n"))
	term.Write([]byte("line two\r\n"))
	term.Write([]byte("line three\r\n"))

	term.mu.Lock()
	captured := len(term.capture)
	term.mu.Unlock()

	expected := len("line one\r\nline two\r\nline three\r\n")
	if captured != expected {
		t.Errorf("capture buffer: got %d bytes, want %d", captured, expected)
	}
}
