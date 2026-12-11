package app

import (
	"errors"
	"io/fs"
	"os"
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
		// A failed set-aside keeps writing where it can: losing the log
		// is worse than a large one.
		if err := l.rotate(); err != nil && l.f == nil {
			return 0, err
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

// rotate sets the current file aside. Windows will not rename onto a file
// that exists, so the older one goes first.
func (l *logFile) rotate() error {
	if err := l.f.Close(); err != nil {
		return err
	}
	l.f = nil
	old := l.path + ".1"
	if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_ = l.open()
		return err
	}
	renamed := os.Rename(l.path, old)
	if err := l.open(); err != nil {
		return err
	}
	return renamed
}

func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	return l.f.Close()
}
