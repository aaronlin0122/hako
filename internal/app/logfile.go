package app

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"sync"
)

// logLimit is how large hako.log grows before it is set aside: the PC runs
// for months without a restart.
const logLimit = 10 << 20

// logFile appends to a file and, once it would pass its limit, moves it to
// path.1 (replacing the one before) and starts a new one. At most twice the
// limit is kept.
type logFile struct {
	mu    sync.Mutex
	path  string
	limit int64
	f     *os.File
	size  int64
}

// tmdbKey is a TMDB v3 key in a URL. Versions before 0.133 logged the URL
// of a TMDB request that failed on the network, the key in its query.
var tmdbKey = regexp.MustCompile(`api_key=[^&\s"]+`)

// scrubKeys blanks out TMDB keys in the log at path and the one set aside
// before it, which hako writes nowhere else.
func scrubKeys(path string) error {
	for _, p := range []string{path, path + ".1", path + ".old"} {
		data, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !bytes.Contains(data, []byte("api_key=")) {
			continue
		}
		clean := tmdbKey.ReplaceAll(data, []byte("api_key=REDACTED"))
		if bytes.Equal(clean, data) {
			continue
		}
		if err := os.WriteFile(p, clean, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func openLog(path string, limit int64) (*logFile, error) {
	l := &logFile{path: path, limit: limit}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *logFile) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, fi.Size()
	return nil
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// A failed reopen left no file: try again on each line.
	if l.f == nil {
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	if l.size > 0 && l.size+int64(len(p)) > l.limit {
		l.rotate()
		if l.f == nil {
			return 0, errLogClosed
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

var errLogClosed = errors.New("log file could not be reopened")

// rotate sets the current file aside as path.1. Windows will not rename
// onto a file that exists, nor away from one another program holds open,
// so the file first moves to a name of its own: if that fails nothing is
// lost, and the next try waits until another limit's worth is written.
func (l *logFile) rotate() {
	_ = l.f.Close()
	l.f = nil
	aside := l.path + ".1"
	moving := l.path + ".old"
	// Left by a set-aside that could not finish: older than path.1 is.
	_ = os.Remove(moving)
	moved := os.Rename(l.path, moving) == nil
	if moved {
		if err := os.Remove(aside); err == nil || errors.Is(err, fs.ErrNotExist) {
			_ = os.Rename(moving, aside)
		}
	}
	if err := l.open(); err != nil {
		return
	}
	if !moved {
		l.size = 0
	}
}

func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	return l.f.Close()
}
