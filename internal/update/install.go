package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
)

// Install downloads the newest release in the background, waits until
// nobody is watching or transferring (unless now), puts it in place and
// restarts on it. The status says downloading once it returns. With now, an
// update that already waits goes ahead at once.
func (m *Manager) Install(ctx context.Context, now bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.busy && now && m.skip != nil:
		close(m.skip)
		m.skip = nil
		return nil
	case m.busy:
		return ErrBusy
	case !m.status.Update:
		return ErrNone
	}
	m.busy = true
	m.status.State, m.status.Done, m.status.Total, m.status.Error = Downloading, 0, 0, nil
	r := m.release
	token, _ := m.token(ctx)
	skip := make(chan struct{})
	if now {
		close(skip)
	} else {
		m.skip = skip
	}
	go func() {
		if err := m.install(context.WithoutCancel(ctx), r, token, skip); err != nil {
			slog.Warn("update failed", "version", r.Tag, "err", err)
		}
	}()
	return nil
}

func (m *Manager) install(ctx context.Context, r release, token string, skip <-chan struct{}) (err error) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.busy, m.skip = false, nil
		m.status.Done, m.status.Total = 0, 0
		if err == nil {
			m.status.State = Restarting
			return
		}
		m.status.State = Failed
		if e, ok := apperr.From(err); ok {
			m.status.Error = e
		} else {
			m.status.Error = ErrDownloadFailed
		}
	}()

	sum, err := m.publishedChecksum(ctx, r.asset(checksumsAsset), token)
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	next := newName(m.opts.Exe)
	defer os.Remove(next) // gone already once renamed
	if err := m.download(ctx, r.asset(Asset), token, next, sum); err != nil {
		return err
	}
	// A file that is whole may still not run, nor be the version it was
	// published as: it is not put in place to find that out.
	if m.opts.Check != nil {
		if err := m.opts.Check(ctx, next, r.Tag); err != nil {
			slog.Warn("downloaded update does not start", "version", r.Tag, "err", err)
			return errors.Join(ErrDoesNotStart, err)
		}
	}
	m.waitIdle(ctx, skip)
	if m.opts.Prepare != nil {
		if err := m.opts.Prepare(ctx); err != nil {
			return err
		}
	}
	// Windows lets a running program be renamed, not replaced, so the old
	// file moves aside; it is removed on the next start.
	previous := OldName(m.opts.Exe)
	if err := os.Rename(m.opts.Exe, previous); err != nil {
		return err
	}
	if err := os.Rename(next, m.opts.Exe); err != nil {
		return errors.Join(err, os.Rename(previous, m.opts.Exe))
	}
	slog.Info("update in place, restarting", "version", r.Tag, "sha256", sum)
	if err := m.opts.Restart(previous); err != nil {
		return errors.Join(err, os.Rename(m.opts.Exe, next), os.Rename(previous, m.opts.Exe))
	}
	return nil
}

// waitIdle returns once nobody is watching or transferring, or skip closes.
func (m *Manager) waitIdle(ctx context.Context, skip <-chan struct{}) {
	if m.opts.Active == nil {
		return
	}
	tick := time.NewTicker(waitPoll)
	defer tick.Stop()
	for m.opts.Active() > 0 {
		select {
		case <-skip:
			return
		default:
		}
		m.mu.Lock()
		m.status.State, m.status.Done, m.status.Total = Waiting, 0, 0
		m.mu.Unlock()
		select {
		case <-skip:
			return
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (m *Manager) publishedChecksum(ctx context.Context, url, token string) (string, error) {
	resp, err := m.get(ctx, url, token, "application/octet-stream")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 2 && strings.TrimPrefix(f[1], "*") == Asset {
			return strings.ToLower(f[0]), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%s is not in %s", Asset, checksumsAsset)
}

// download saves url to path, hashing it on the way, and keeps it only if
// the hash is the published one.
func (m *Manager) download(ctx context.Context, url, token, path, want string) error {
	resp, err := m.get(ctx, url, token, "application/octet-stream")
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	defer resp.Body.Close()
	m.mu.Lock()
	m.status.Total = resp.ContentLength
	m.mu.Unlock()

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, progressWriter{m}), resp.Body)
	if err == nil {
		// On disk before it is renamed into place: a power cut must not
		// leave an empty hako.exe.
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return errors.Join(ErrDownloadFailed, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%w: got %s, want %s", ErrChecksum, got, want)
	}
	return nil
}

type progressWriter struct{ m *Manager }

func (p progressWriter) Write(b []byte) (int, error) {
	p.m.mu.Lock()
	p.m.status.Done += int64(len(b))
	p.m.mu.Unlock()
	return len(b), nil
}

// oldStamp is the time in an OldName, local time.
const oldStamp = "20060102150405"

// keepOld is how long a replaced hako.exe is kept: whatever restarts hako
// on the new one puts it back if the new one does not stay running, and
// removes it once it does.
const keepOld = 30 * time.Minute

// OldName is where a replaced hako.exe waits to be removed.
func OldName(exe string) string {
	return strings.TrimSuffix(exe, ".exe") + ".old-" + time.Now().Format(oldStamp) + ".exe"
}

// newName is where an update is downloaded: a name ending in .exe, so it
// can be run to check it before it is put in place.
func newName(exe string) string { return strings.TrimSuffix(exe, ".exe") + ".new.exe" }

// FailedName is where a new hako.exe that did not start is moved when the
// old one is put back.
func FailedName(exe string) string {
	return strings.TrimSuffix(exe, ".exe") + ".failed-" + time.Now().Format("20060102150405") + ".exe"
}

// cleanUp removes what earlier updates left next to hako.exe (a file still
// running, such as the tray's, stays until a later start) and reports
// whether one of them was rolled back. A file replaced moments ago stays:
// this may be the new version starting, which could still be rolled back.
func (m *Manager) cleanUp() (rolledBack bool) {
	base := strings.TrimSuffix(m.opts.Exe, ".exe")
	for _, pattern := range []string{base + ".old-*.exe", base + ".failed-*.exe", newName(m.opts.Exe)} {
		matches, _ := filepath.Glob(pattern)
		for _, p := range matches {
			if strings.Contains(p, ".failed-") {
				rolledBack = true
			}
			if stamp, ok := strings.CutPrefix(p, base+".old-"); ok {
				at, err := time.ParseInLocation(oldStamp, strings.TrimSuffix(stamp, ".exe"), time.Local)
				if err == nil && time.Since(at) < keepOld {
					continue
				}
			}
			_ = os.Remove(p)
		}
	}
	return rolledBack
}
