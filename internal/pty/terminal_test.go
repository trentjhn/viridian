package pty

import (
	"fmt"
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

func TestScrollRenderLiveView(t *testing.T) {
	term := NewTerminal(40, 5)

	// Write 3 lines — fits in viewport, no scrollback needed
	term.Write([]byte("line one\r\n"))
	term.Write([]byte("line two\r\n"))
	term.Write([]byte("line three"))

	content, totalLines := term.ScrollRender(40, 5, 0)
	if totalLines < 3 {
		t.Errorf("totalLines: got %d, want >= 3", totalLines)
	}
	if content == "" {
		t.Error("content should not be empty")
	}
}

func TestScrollRenderScrolledUp(t *testing.T) {
	term := NewTerminal(40, 3)

	// Write more lines than the viewport holds
	for i := 0; i < 20; i++ {
		term.Write([]byte(fmt.Sprintf("line %02d\r\n", i)))
	}

	// Scrolled up by 5 lines — should see earlier content
	content, totalLines := term.ScrollRender(40, 3, 5)
	if totalLines < 20 {
		t.Errorf("totalLines: got %d, want >= 20", totalLines)
	}
	if content == "" {
		t.Error("content should not be empty when scrolled up")
	}
}

func TestScrollRenderClamps(t *testing.T) {
	term := NewTerminal(40, 5)
	term.Write([]byte("short\r\n"))

	// Scroll offset way beyond content — should clamp
	_, totalLines := term.ScrollRender(40, 5, 9999)
	if totalLines < 1 {
		t.Errorf("totalLines: got %d, want >= 1", totalLines)
	}
}
