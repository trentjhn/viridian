package store

import (
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

// debounceWindow coalesces SQLite's burst of write events from a single
// commit (data write + journal cleanup) into one Changes signal.
const debounceWindow = 30 * time.Millisecond

// Watcher emits a signal on Changes whenever session.db is written to.
// It survives the database file not existing yet by watching the parent
// directory and filtering events to the target filename.
type Watcher struct {
	fs      *fsnotify.Watcher
	dbPath  string
	changes chan struct{}
	done    chan struct{}
}

// NewWatcher initializes the data directory if needed and starts watching.
func NewWatcher() (*Watcher, error) {
	dbPath, err := DBPath()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	fs, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := fs.Add(dir); err != nil {
		fs.Close()
		return nil, err
	}

	w := &Watcher{
		fs:      fs,
		dbPath:  dbPath,
		changes: make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

// Changes is the read-only channel callers consume to learn about writes.
func (w *Watcher) Changes() <-chan struct{} { return w.changes }

// Close stops the watcher goroutine and releases the fsnotify resources.
func (w *Watcher) Close() error {
	close(w.done)
	return w.fs.Close()
}

func (w *Watcher) loop() {
	var timer *time.Timer
	fire := func() {
		select {
		case w.changes <- struct{}{}:
		default:
			// receiver is busy; the next event will catch it up
		}
	}

	for {
		select {
		case <-w.done:
			return

		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			if ev.Name != w.dbPath {
				continue
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create) == 0 {
				continue
			}
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(debounceWindow, fire)

		case <-w.fs.Errors:
			// fsnotify errors are non-fatal; keep watching
		}
	}
}
