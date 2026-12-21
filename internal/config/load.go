package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
)

// Load reads the config file, defaults for what it leaves out. A file that
// does not exist is the defaults, written once so the user has something to
// edit; a file that does not parse is an error naming its line.
func Load() (Config, error) {
	c := Default()
	path, err := Path()
	if err != nil {
		return c, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			_ = os.WriteFile(path, []byte(Template), 0o644)
		}
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return Parse(b, path)
}

// Parse decodes TOML into the defaults, so a key left out keeps its default.
func Parse(b []byte, path string) (Config, error) {
	c := Default()
	md, err := toml.Decode(string(b), &c)
	if err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return Default(), fmt.Errorf("%s: unknown settings: %s", path, strings.Join(keys, ", "))
	}
	if err := c.valid(); err != nil {
		return Default(), err
	}
	return c, nil
}

// valid reports what a config may not say.
func (c Config) valid() error {
	switch c.Appearance.Theme {
	case "", "dark", "light":
	default:
		return fmt.Errorf("appearance.theme: %q is not dark, light or empty", c.Appearance.Theme)
	}
	if c.Font.Size <= 0 {
		return fmt.Errorf("font.size: %v is not positive", c.Font.Size)
	}
	switch c.Terminal.ExitAction {
	case "close", "keep", "restart":
	default:
		return fmt.Errorf("terminal.exit_action: %q is not close, keep or restart", c.Terminal.ExitAction)
	}
	switch c.Terminal.CursorStyle {
	case "block", "bar", "underline":
	default:
		return fmt.Errorf("terminal.cursor_style: %q is not block, bar or underline", c.Terminal.CursorStyle)
	}
	if _, _, err := ResolveTerminalTheme(c.Terminal.Theme); err != nil {
		return err
	}
	return nil
}

// Watcher reports the file changing on disk, so edits reload without a
// restart.
type Watcher struct {
	path  string
	mod   time.Time
	size  int64
	every time.Duration
	stop  chan struct{}
	done  chan struct{}
	once  sync.Once
}

// Watch polls path every d for a change of its modification time or size.
func Watch(path string, d time.Duration, onChange func(Config, error)) *Watcher {
	w := &Watcher{path: path, every: d, stop: make(chan struct{}), done: make(chan struct{})}
	if st, err := os.Stat(path); err == nil {
		w.mod, w.size = st.ModTime(), st.Size()
	}
	go func() {
		defer close(w.done)
		t := time.NewTicker(d)
		defer t.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-t.C:
			}
			st, err := os.Stat(w.path)
			if err != nil || (st.ModTime().Equal(w.mod) && st.Size() == w.size) {
				continue
			}
			w.mod, w.size = st.ModTime(), st.Size()
			// Wait for a write in progress to settle before reading.
			time.Sleep(50 * time.Millisecond)
			select {
			case <-w.stop:
				return
			default:
			}
			c, err := Load()
			select {
			case <-w.stop:
				return
			default:
			}
			onChange(c, err)
		}
	}()
	return w
}

// Stop ends the watch and waits for its goroutine to finish.
func (w *Watcher) Stop() {
	w.once.Do(func() { close(w.stop) })
	<-w.done
}
