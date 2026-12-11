package app

import (
	"log"
	"log/slog"
	"strings"
)

// serverLog takes net/http's own error lines. Failed TLS handshakes come
// from anyone on the internet who reaches the public port (scanners, or
// clients asking for some other site's name) and need no attention, so
// they go out at debug level, which the log leaves out; the rest stay
// warnings.
type serverLog struct{}

func (serverLog) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	if strings.HasPrefix(msg, "http: TLS handshake error") {
		slog.Debug(msg)
	} else {
		slog.Warn(msg)
	}
	return len(p), nil
}

func newServerLog() *log.Logger { return log.New(serverLog{}, "", 0) }
