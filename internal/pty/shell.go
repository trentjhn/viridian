package pty

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	ptylib "github.com/creack/pty"
)

type Shell struct {
	ptmx     *os.File
	cmd      *exec.Cmd
	outputCh chan struct{}
	doneCh   chan error
	output   io.Writer

	closeOnce sync.Once
}

func Start(cols, rows int, output io.Writer) (*Shell, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}

	cmd := exec.Command(shell)
	cmd.Env = append(os.Environ(),
		"TERM=xterm-256color",
		fmt.Sprintf("COLUMNS=%d", cols),
		fmt.Sprintf("LINES=%d", rows),
	)

	ptmx, err := ptylib.StartWithSize(cmd, &ptylib.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		return nil, fmt.Errorf("start pty: %w", err)
	}

	s := &Shell{
		ptmx:     ptmx,
		cmd:      cmd,
		outputCh: make(chan struct{}, 1),
		doneCh:   make(chan error, 1),
		output:   output,
	}

	go s.readLoop()

	return s, nil
}

func (s *Shell) Write(p []byte) (int, error) {
	return s.ptmx.Write(p)
}

func (s *Shell) Resize(cols, rows int) error {
	return ptylib.Setsize(s.ptmx, &ptylib.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
}

func (s *Shell) Close() error {
	var closeErr error
	s.closeOnce.Do(func() {
		closeErr = s.ptmx.Close()
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		_ = s.cmd.Wait()
	})
	return closeErr
}

func (s *Shell) Output() <-chan struct{} {
	return s.outputCh
}

func (s *Shell) Done() <-chan error {
	return s.doneCh
}

// Non-blocking send on outputCh coalesces rapid PTY output into a single notification.
func (s *Shell) readLoop() {
	buf := make([]byte, 32*1024)
	for {
		n, err := s.ptmx.Read(buf)
		if n > 0 {
			_, _ = s.output.Write(buf[:n])
			select {
			case s.outputCh <- struct{}{}:
			default:
			}
		}
		if err != nil {
			if err == io.EOF {
				s.doneCh <- nil
			} else {
				s.doneCh <- err
			}
			close(s.outputCh)
			return
		}
	}
}
