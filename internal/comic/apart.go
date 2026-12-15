package comic

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/child"
)

// ChildCommand is the command hako runs itself with to make a view apart:
// hako view-volume <volume> <view folder>.
const ChildCommand = "view-volume"

// stallAfter is how long the process making a view may go without a page
// done before it is stopped: a volume made to keep it busy for hours holds
// up every task queued behind it.
const stallAfter = 10 * time.Minute

// childMemory is the memory the process making a view aims to stay under,
// and childMemoryCap where Windows ends it: Go's own aim is no limit, and
// Windows has nothing that ends a process eating all memory.
const (
	childMemory    = 2 << 30
	childMemoryCap = 4 << 30
)

// ErrTooSlow is a volume whose view stopped making pages.
var ErrTooSlow = apperr.New(apperr.Invalid, "comic_too_slow")

// BuildViewApart makes the view of the volume at path in dir as BuildView
// does, in a process of its own run as exe: a volume made to exhaust
// memory takes down that process, not hako, and one that stalls is
// stopped.
func BuildViewApart(ctx context.Context, exe, path, dir string, progress func(done, total int)) ([]Page, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	cmd := exec.CommandContext(ctx, exe, ChildCommand, path, dir)
	cmd.WaitDelay = 5 * time.Second
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4 << 10}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := child.Start(cmd, childMemoryCap); err != nil {
		return nil, err
	}
	stall := time.AfterFunc(stallAfter, func() { cancel(ErrTooSlow) })
	defer stall.Stop()
	var result string
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		stall.Reset(stallAfter)
		f := strings.Fields(lines.Text())
		switch {
		case len(f) == 3 && f[0] == "progress":
			done, err1 := strconv.Atoi(f[1])
			total, err2 := strconv.Atoi(f[2])
			if err1 == nil && err2 == nil && progress != nil {
				progress(done, total)
			}
		case len(f) >= 1 && (f[0] == "ok" || f[0] == "error"):
			result = lines.Text()
		}
	}
	waitErr := cmd.Wait()
	// A process stopped or killed part way leaves the pages it made, which
	// only it would have cleared away.
	if f := strings.Fields(result); len(f) != 1 || f[0] != "ok" {
		_ = os.RemoveAll(newDir(dir))
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	switch f := strings.Fields(result); {
	case len(f) == 1 && f[0] == "ok":
		return ReadView(dir)
	case len(f) == 2 && f[0] == "error":
		if known, ok := childErrors[f[1]]; ok {
			return nil, known
		}
	}
	slog.Warn("comic: making a view failed", "volume", path, "err", waitErr, "stderr", stderr.String())
	return nil, ErrUnreadable
}

// childErrors are the errors the process making a view tells by code.
var childErrors = func() map[string]error {
	m := map[string]error{}
	for _, err := range []error{ErrUnknownFormat, ErrNoPages, ErrEncrypted, ErrNotPictures, ErrUnreadable,
		ErrPageTooLarge, ErrPDFTooLarge, ErrTooLarge, ErrViewTooLarge} {
		if e, ok := apperr.From(err); ok {
			m[e.Code] = err
		}
	}
	return m
}()

// RunChild is the process BuildViewApart starts: it makes the view of the
// volume at args[0] in args[1], telling its progress and its outcome on
// standard output.
func RunChild(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: hako %s <volume> <view folder>", ChildCommand)
	}
	debug.SetMemoryLimit(childMemory)
	say := func(format string, a ...any) { fmt.Fprintf(os.Stdout, format+"\n", a...) }
	err := func() error {
		ctx := context.Background()
		v, err := Open(ctx, args[0])
		if err != nil {
			return err
		}
		say("progress 0 %d", v.Pages())
		_, err = BuildView(ctx, v, args[1], func(done, total int) { say("progress %d %d", done, total) })
		return err
	}()
	if err != nil {
		code := "unknown"
		if e, ok := apperr.From(err); ok {
			code = e.Code
		}
		say("error %s", code)
		return err
	}
	say("ok")
	return nil
}

// limitedWriter keeps the first n bytes written to it.
type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		l.n -= k
		if _, err := l.w.Write(p[:k]); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}
