package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/trentjhn/viridian/internal/pty"
	"github.com/trentjhn/viridian/internal/store"
	"github.com/trentjhn/viridian/internal/tracker"
	"github.com/trentjhn/viridian/internal/transcript"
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
	shellFocused   bool
	shellExited    bool
	shellScroll    int // 0 = live view, >0 = lines scrolled up from bottom
	shellPaneH     int // total height including border (dynamic)
	shellRows      int // inner rows excluding border (dynamic)
	diffFileView   *panels.FileView
	diffFilePath   string
	diffNeedsCenter bool

	// Transcript reader (JSONL)
	transcriptReader *transcript.SessionReader
	transcriptStats  tracker.Summary

	// Memory
	memories []store.SessionMemory
	project  string
	cwd      string

	// Copy mode
	copyMode      bool
	copyBlocks    []string
	copyInput     string
	copyScroll    int
	previousTab   panels.Tab
	copyFlash     string
	copyFlashTime time.Time
}

func NewAppModel(width, height int) (AppModel, error) {
	w, err := store.NewWatcher()
	if err != nil {
		return AppModel{}, err
	}

	// Shell starts focused → gets 70% of space
	paneH, rows := panels.ShellDimensions(true, height)

	shellCols := width - 2
	term := pty.NewTerminal(shellCols, rows)
	shell, err := pty.Start(shellCols, rows, term)
	if err != nil {
		_ = w.Close()
		return AppModel{}, err
	}

	cwd, _ := os.Getwd()
	project := filepath.Base(cwd)

	return AppModel{
		width:        width,
		height:       height,
		watcher:      w,
		activeTab:    panels.TabActivity,
		sessionStart: time.Now(),
		shell:        shell,
		terminal:     term,
		shellFocused: true,
		shellPaneH:   paneH,
		shellRows:    rows,
		project:      project,
		cwd:          cwd,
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
		m.shellPaneH, m.shellRows = panels.ShellDimensions(m.shellFocused, msg.Height)
		shellCols := msg.Width - 2
		m.terminal.Resize(shellCols, m.shellRows)
		_ = m.shell.Resize(shellCols, m.shellRows)

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlS {
			if m.shellExited {
				m.shellPaneH, m.shellRows = panels.ShellDimensions(true, m.height)
				shellCols := m.width - 2
				term := pty.NewTerminal(shellCols, m.shellRows)
				shell, err := pty.Start(shellCols, m.shellRows, term)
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
			m.shellPaneH, m.shellRows = panels.ShellDimensions(m.shellFocused, m.height)
			shellCols := m.width - 2
			m.terminal.Resize(shellCols, m.shellRows)
			_ = m.shell.Resize(shellCols, m.shellRows)
			return m, nil
		}

		// Copy mode input handling
		if m.copyMode {
			switch msg.String() {
			case "esc":
				m.copyMode = false
				m.activeTab = m.previousTab
			case "enter":
				m.executeCopy()
				m.copyMode = false
				m.activeTab = m.previousTab
			case "j", "down":
				m.copyScroll += 3
			case "k", "up":
				m.copyScroll -= 3
				if m.copyScroll < 0 {
					m.copyScroll = 0
				}
			case "backspace":
				if len(m.copyInput) > 0 {
					m.copyInput = m.copyInput[:len(m.copyInput)-1]
				}
			default:
				s := msg.String()
				if len(s) == 1 && (s[0] >= '0' && s[0] <= '9' || s[0] == '-') {
					m.copyInput += s
				}
			}
			return m, nil
		}

		if m.shellFocused {
			switch msg.Type {
			case tea.KeyShiftUp:
				m.shellScroll += 3
				m.clampShellScroll()
				return m, nil
			case tea.KeyShiftDown:
				m.shellScroll -= 3
				if m.shellScroll < 0 {
					m.shellScroll = 0
				}
				return m, nil
			}

			// Any key forwarded to PTY snaps back to live view
			b := keyToBytes(msg)
			if b != nil {
				if m.shellScroll > 0 {
					m.shellScroll = 0
				}
				_, _ = m.shell.Write(b)
			}
			return m, nil
		}

		switch msg.String() {
		case "q", "ctrl+c":
			_ = m.shell.Close()
			_ = m.watcher.Close()
			if m.transcriptReader != nil {
				_ = m.transcriptReader.Close()
			}
			return m, tea.Quit
		case "1":
			m.activeTab = panels.TabActivity
		case "2":
			m.activeTab = panels.TabStats
		case "3":
			m.activeTab = panels.TabMemory
			if mems, err := store.GetRecentMemories(m.project, 20); err == nil {
				m.memories = mems
			}
		case "4":
			m.activeTab = panels.TabDiffs
		case "c":
			if m.transcriptReader == nil {
				return m, nil
			}
			latest := m.transcriptReader.LatestTextResponses(1)
			if len(latest) == 0 {
				m.copyFlash = "no responses to copy"
				m.copyFlashTime = time.Now()
				return m, nil
			}
			blocks := transcript.ParseBlocks(latest[0].TextContent)
			if len(blocks) == 0 {
				m.copyFlash = "no responses to copy"
				m.copyFlashTime = time.Now()
				return m, nil
			}
			m.copyMode = true
			m.copyBlocks = blocks
			m.copyInput = ""
			m.copyScroll = 0
			m.previousTab = m.activeTab
			return m, nil
		default:
			if m.activeTab == panels.TabDiffs {
				diffEvents := panels.FilterDiffEvents(m.events, m.cwd)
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
			shellTop := m.height - m.shellPaneH
			if msg.Y >= shellTop {
				m.shellFocused = true
			} else {
				m.shellFocused = false
			}
			return m, nil
		}
		if m.shellFocused {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				m.shellScroll += 3
				m.clampShellScroll()
			case tea.MouseButtonWheelDown:
				m.shellScroll -= 3
				if m.shellScroll < 0 {
					m.shellScroll = 0
				}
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

		// Start transcript reader for current session
		var cmds []tea.Cmd
		if m.currentSession != "" {
			if path, err := transcript.DiscoverPath(m.currentSession); err == nil {
				if tr, err := transcript.NewSessionReader(path); err == nil {
					m.transcriptReader = tr
					m.transcriptStats = tracker.SummarizeTranscript(tr.Turns())
					cmds = append(cmds, waitForTranscript(tr))
				}
			}
		}
		if len(cmds) > 0 {
			return m, tea.Batch(cmds...)
		}

	case dbChangedMsg:
		return m, tea.Batch(fetchDelta(m.lastID), waitForChange(m.watcher))

	case deltaEventsMsg:
		if len(msg.events) > 0 {
			m.events = prepend(msg.events, m.events, maxEvents)
			m.lastID = highestID(msg.events)
			m.stats = tracker.Estimate(m.events)

			newSession, _ := store.CurrentSessionID()
			if newSession != m.currentSession && newSession != "" {
				m.currentSession = newSession
				if path, err := transcript.DiscoverPath(newSession); err == nil {
					if m.transcriptReader != nil {
						_ = m.transcriptReader.SwitchSession(path)
						m.transcriptStats = tracker.SummarizeTranscript(m.transcriptReader.Turns())
					} else {
						// First time: session wasn't available at init
						if tr, err := transcript.NewSessionReader(path); err == nil {
							m.transcriptReader = tr
							m.transcriptStats = tracker.SummarizeTranscript(tr.Turns())
							return m, waitForTranscript(tr)
						}
					}
				}
			}
		}

	case transcriptChangedMsg:
		if m.transcriptReader != nil {
			m.transcriptStats = tracker.SummarizeTranscript(m.transcriptReader.Turns())
			return m, waitForTranscript(m.transcriptReader)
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
	var shellTotalLines int
	if m.shellScroll > 0 && m.terminal != nil {
		shellContent, shellTotalLines = m.terminal.ScrollRender(shellCols, m.shellRows, m.shellScroll)
	} else if m.terminal != nil {
		shellContent = m.terminal.Render(shellCols, m.shellRows, m.shellFocused)
	}
	return panels.Render(m.width, m.height, panels.State{
		ActiveTab:       m.activeTab,
		Events:          m.events,
		SessionStart:    m.sessionStart,
		Err:             m.err,
		CurrentSession:  m.currentSession,
		Stats:           m.stats,
		TranscriptStats: m.transcriptStats,
		DiffIdx:         m.diffIdx,
		DiffScroll:      m.diffScroll,
		DiffFileView:    m.diffFileView,
		ShellContent:    shellContent,
		ShellFocused:      m.shellFocused,
		ShellExited:       m.shellExited,
		ShellPaneH:        m.shellPaneH,
		ShellRows:         m.shellRows,
		ShellScrollOffset: m.shellScroll,
		ShellTotalLines:   shellTotalLines,
		CopyMode:        m.copyMode,
		CopyBlocks:      m.copyBlocks,
		CopyInput:       m.copyInput,
		CopyScroll:      m.copyScroll,
		Memories:        m.memories,
		CWD:             m.cwd,
		CopyFlash:       m.copyFlash,
		CopyFlashTime:   m.copyFlashTime,
	})
}

// ─── copy helpers ────────────────────────────────────────────────────

func (m *AppModel) executeCopy() {
	if len(m.copyBlocks) == 0 {
		return
	}

	var selected []string
	if m.copyInput == "" {
		selected = m.copyBlocks
	} else {
		selected = selectBlocks(m.copyBlocks, m.copyInput)
	}

	if len(selected) == 0 {
		m.copyFlash = "invalid selection"
		m.copyFlashTime = time.Now()
		return
	}

	text := strings.Join(selected, "\n\n")
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		m.copyFlash = "clipboard error"
		m.copyFlashTime = time.Now()
		return
	}

	m.copyFlash = fmt.Sprintf("copied %d chars to clipboard", len(text))
	m.copyFlashTime = time.Now()
}

func selectBlocks(blocks []string, input string) []string {
	input = strings.TrimSpace(input)
	var result []string

	if strings.Contains(input, "-") {
		parts := strings.SplitN(input, "-", 2)
		start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil {
			return nil
		}
		for i := start; i <= end && i <= len(blocks); i++ {
			if i >= 1 {
				result = append(result, blocks[i-1])
			}
		}
		return result
	}

	n, err := strconv.Atoi(input)
	if err != nil {
		return nil
	}
	if n >= 1 && n <= len(blocks) {
		return []string{blocks[n-1]}
	}
	return nil
}

// ─── shell scroll helpers ───────────────────────────────────────────

// clampShellScroll caps shellScroll to the actual content height.
// Must be called in Update(), never in View() (value receiver).
func (m *AppModel) clampShellScroll() {
	if m.terminal == nil || m.shellScroll <= 0 {
		return
	}
	shellCols := m.width - 2
	_, totalLines := m.terminal.ScrollRender(shellCols, m.shellRows, m.shellScroll)
	maxScroll := totalLines - m.shellRows
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.shellScroll > maxScroll {
		m.shellScroll = maxScroll
	}
}

// ─── diff helpers ────────────────────────────────────────────────────

func (m *AppModel) ensureDiffFileView() {
	diffEvents := panels.FilterDiffEvents(m.events, m.cwd)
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

func (m *AppModel) applyCenterScroll() {
	if !m.diffNeedsCenter {
		return
	}
	m.diffNeedsCenter = false

	if m.diffFileView == nil || m.diffFileView.Err != nil {
		return
	}
	diffEvents := panels.FilterDiffEvents(m.events, m.cwd)
	if m.diffIdx >= len(diffEvents) {
		return
	}
	anchor := diffEvents[m.diffIdx].Payloads[0].AnchorLine
	if anchor <= 0 {
		return
	}
	bodyH := m.height - 5 - m.shellPaneH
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
type transcriptChangedMsg struct{}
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

func waitForTranscript(r *transcript.SessionReader) tea.Cmd {
	return func() tea.Msg {
		_, ok := <-r.Changes()
		if !ok {
			return nil
		}
		return transcriptChangedMsg{}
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
	s := msg.String()
	if strings.HasPrefix(s, "ctrl+") && len(s) == 6 {
		ch := s[5]
		if ch >= 'a' && ch <= 'z' {
			return []byte{ch - 'a' + 1}
		}
	}
	return nil
}
