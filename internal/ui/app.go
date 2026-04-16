package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/trentjhn/viridian/internal/pty"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/tracker"
	"github.com/trentjhn/viridian/internal/ui/panels"
)

const maxEvents = 200

type AppModel struct {
	width        int
	height       int
	events       []store.Event
	lastID       int
	watcher      *store.Watcher
	err          error
	activeTab    panels.Tab
	sessionStart time.Time

	currentSession string
	stats          tracker.Summary
	diffIdx        int
	diffScroll     int
	shell          *pty.Shell
	terminal       *pty.Terminal
	shellFocused    bool
	shellExited     bool
	diffFileView    *panels.FileView
	diffFilePath    string
	diffNeedsCenter bool
}

func NewAppModel(width, height int) (AppModel, error) {
	w, err := store.NewWatcher()
	if err != nil {
		return AppModel{}, err
	}

	shellCols := width - 2
	term := pty.NewTerminal(shellCols, panels.ShellRows)
	shell, err := pty.Start(shellCols, panels.ShellRows, term)
	if err != nil {
		_ = w.Close()
		return AppModel{}, err
	}

	return AppModel{
		width:        width,
		height:       height,
		watcher:      w,
		activeTab:    panels.TabActivity,
		sessionStart: time.Now(),
		shell:        shell,
		terminal:     term,
		shellFocused: true,
	}, nil
}

func (m AppModel) Init() tea.Cmd {
	return tea.Batch(
		loadInitial(),
		waitForChange(m.watcher),
		waitForShellOutput(m.shell),
	)
}

func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		shellCols := msg.Width - 2
		m.terminal.Resize(shellCols, panels.ShellRows)
		_ = m.shell.Resize(shellCols, panels.ShellRows)
		// If the terminal is too small for the shell pane, force focus to tabs
		// so the user isn't typing into an invisible shell.
		if msg.Height-2-panels.ShellPaneH < 6 {
			m.shellFocused = false
		}

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlS {
			if m.shellExited {
				shellCols := m.width - 2
				term := pty.NewTerminal(shellCols, panels.ShellRows)
				shell, err := pty.Start(shellCols, panels.ShellRows, term)
				if err == nil {
					m.shell = shell
					m.terminal = term
					m.shellExited = false
					m.shellFocused = true
					return m, waitForShellOutput(m.shell)
				}
				return m, nil
			}
			m.shellFocused = !m.shellFocused
			return m, nil
		}

		if m.shellFocused {
			if b := keyToBytes(msg); b != nil {
				_, _ = m.shell.Write(b)
			}
			return m, nil
		}

		switch msg.String() {
		case "q", "ctrl+c":
			_ = m.shell.Close()
			_ = m.watcher.Close()
			return m, tea.Quit
		case "1":
			m.activeTab = panels.TabActivity
		case "2":
			m.activeTab = panels.TabStats
		case "3":
			m.activeTab = panels.TabMemory
		case "4":
			m.activeTab = panels.TabDiffs
		default:
			if m.activeTab == panels.TabDiffs {
				diffEvents := panels.FilterDiffEvents(m.events)
				maxIdx := len(diffEvents) - 1
				switch msg.String() {
				case "h", "left":
					if m.diffIdx > 0 {
						m.diffIdx--
						m.diffScroll = 0
						m.diffFileView = nil
						m.diffNeedsCenter = true
					}
				case "l", "right":
					if m.diffIdx < maxIdx {
						m.diffIdx++
						m.diffScroll = 0
						m.diffFileView = nil
						m.diffNeedsCenter = true
					}
				case "j", "down":
					m.diffScroll += 3
				case "k", "up":
					m.diffScroll -= 3
					if m.diffScroll < 0 {
						m.diffScroll = 0
					}
				case "enter":
					m.diffNeedsCenter = true
				}
			}
		}
		m.ensureDiffFileView()
		m.applyCenterScroll()
		return m, nil

	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			shellTop := m.height - panels.ShellPaneH
			if msg.Y >= shellTop {
				m.shellFocused = true
			} else {
				m.shellFocused = false
			}
			return m, nil
		}
		if !m.shellFocused && m.activeTab == panels.TabDiffs {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				m.diffScroll -= 3
				if m.diffScroll < 0 {
					m.diffScroll = 0
				}
			case tea.MouseButtonWheelDown:
				m.diffScroll += 3
			}
		}
		return m, nil

	case initialEventsMsg:
		m.events = msg.events
		m.lastID = highestID(msg.events)
		m.stats = tracker.Estimate(m.events)
		m.currentSession, _ = store.CurrentSessionID()

	case dbChangedMsg:
		return m, tea.Batch(fetchDelta(m.lastID), waitForChange(m.watcher))

	case deltaEventsMsg:
		if len(msg.events) > 0 {
			m.events = prepend(msg.events, m.events, maxEvents)
			m.lastID = highestID(msg.events)
			m.stats = tracker.Estimate(m.events)
			m.currentSession, _ = store.CurrentSessionID()
		}

	case shellOutputMsg:
		return m, waitForShellOutput(m.shell)

	case shellDoneMsg:
		m.shellExited = true
		m.shellFocused = false

	case errMsg:
		m.err = msg.err
	}
	m.ensureDiffFileView()
	return m, nil
}

func (m AppModel) View() string {
	shellCols := m.width - 2
	var shellContent string
	if m.terminal != nil {
		shellContent = m.terminal.Render(shellCols, panels.ShellRows, m.shellFocused)
	}
	return panels.Render(m.width, m.height, panels.State{
		ActiveTab:      m.activeTab,
		Events:         m.events,
		SessionStart:   m.sessionStart,
		Err:            m.err,
		CurrentSession: m.currentSession,
		Stats:          m.stats,
		DiffIdx:        m.diffIdx,
		DiffScroll:     m.diffScroll,
		DiffFileView:   m.diffFileView,
		ShellContent:   shellContent,
		ShellFocused:   m.shellFocused,
		ShellExited:    m.shellExited,
	})
}

func (m *AppModel) ensureDiffFileView() {
	diffEvents := panels.FilterDiffEvents(m.events)
	if len(diffEvents) == 0 || m.diffIdx >= len(diffEvents) {
		return
	}
	de := diffEvents[m.diffIdx]
	filePath := de.Payloads[0].FilePath
	if m.diffFileView != nil && m.diffFilePath == filePath {
		return
	}
	fv := panels.NewFileView(filePath, de.Payloads)
	m.diffFileView = &fv
	m.diffFilePath = filePath
}

// applyCenterScroll computes a centered scroll offset when the centering
// flag is set, then clears the flag. Called in Update() so the offset is
// baked into diffScroll before View() runs.
func (m *AppModel) applyCenterScroll() {
	if !m.diffNeedsCenter {
		return
	}
	m.diffNeedsCenter = false

	if m.diffFileView == nil || m.diffFileView.Err != nil {
		return
	}
	diffEvents := panels.FilterDiffEvents(m.events)
	if m.diffIdx >= len(diffEvents) {
		return
	}
	anchor := diffEvents[m.diffIdx].Payloads[0].AnchorLine
	if anchor <= 0 {
		return
	}
	// Approximate viewport: height minus top/tab strips (2), main border (2),
	// nav bar (1), and shell pane.
	bodyH := m.height - 5 - panels.ShellPaneH
	if bodyH < 1 {
		bodyH = 1
	}
	m.diffScroll = anchor - bodyH/2
	if m.diffScroll < 0 {
		m.diffScroll = 0
	}
}

// ─── messages ──────────────────────────────────────────────────────────

type initialEventsMsg struct{ events []store.Event }
type deltaEventsMsg struct{ events []store.Event }
type dbChangedMsg struct{}
type shellOutputMsg struct{}
type shellDoneMsg struct{}
type errMsg struct{ err error }

// ─── commands ──────────────────────────────────────────────────────────

func loadInitial() tea.Cmd {
	return func() tea.Msg {
		events, err := store.GetRecent(maxEvents)
		if err != nil {
			return errMsg{err}
		}
		return initialEventsMsg{events: events}
	}
}

func fetchDelta(sinceID int) tea.Cmd {
	return func() tea.Msg {
		events, err := store.GetSince(sinceID, maxEvents)
		if err != nil {
			return errMsg{err}
		}
		return deltaEventsMsg{events: events}
	}
}

func waitForChange(w *store.Watcher) tea.Cmd {
	return func() tea.Msg {
		_, ok := <-w.Changes()
		if !ok {
			return nil
		}
		return dbChangedMsg{}
	}
}

func waitForShellOutput(s *pty.Shell) tea.Cmd {
	return func() tea.Msg {
		_, ok := <-s.Output()
		if !ok {
			return shellDoneMsg{}
		}
		return shellOutputMsg{}
	}
}

// ─── helpers ───────────────────────────────────────────────────────────

func highestID(events []store.Event) int {
	max := 0
	for _, e := range events {
		if e.ID > max {
			max = e.ID
		}
	}
	return max
}

func prepend(newer, existing []store.Event, limit int) []store.Event {
	combined := make([]store.Event, 0, len(newer)+len(existing))
	combined = append(combined, newer...)
	combined = append(combined, existing...)
	if len(combined) > limit {
		combined = combined[:limit]
	}
	return combined
}

// keyToBytes translates a BubbleTea KeyMsg into raw bytes suitable for
// writing to the PTY. Returns nil for keys that have no byte representation.
func keyToBytes(msg tea.KeyMsg) []byte {
	if msg.Type == tea.KeyRunes {
		return []byte(string(msg.Runes))
	}
	switch msg.Type {
	case tea.KeyEnter:
		return []byte{'\r'}
	case tea.KeyBackspace:
		return []byte{'\x7f'}
	case tea.KeyTab:
		return []byte{'\t'}
	case tea.KeySpace:
		return []byte{' '}
	case tea.KeyEsc:
		return []byte{'\x1b'}
	case tea.KeyUp:
		return []byte("\x1b[A")
	case tea.KeyDown:
		return []byte("\x1b[B")
	case tea.KeyRight:
		return []byte("\x1b[C")
	case tea.KeyLeft:
		return []byte("\x1b[D")
	case tea.KeyHome:
		return []byte("\x1b[H")
	case tea.KeyEnd:
		return []byte("\x1b[F")
	case tea.KeyDelete:
		return []byte("\x1b[3~")
	case tea.KeyPgUp:
		return []byte("\x1b[5~")
	case tea.KeyPgDown:
		return []byte("\x1b[6~")
	case tea.KeyShiftTab:
		return []byte("\x1b[Z")
	}
	// Ctrl+letter: extract from string representation.
	s := msg.String()
	if strings.HasPrefix(s, "ctrl+") && len(s) == 6 {
		ch := s[5]
		if ch >= 'a' && ch <= 'z' {
			return []byte{ch - 'a' + 1}
		}
	}
	return nil
}
