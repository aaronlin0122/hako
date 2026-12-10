// Package app wires hako's services together and runs the HTTP server.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/api"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/config"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/share"
	"github.com/aaronlin0122/hako/web"
)

// Handler builds the full HTTP handler: the API under /api and the web app
// everywhere else.
func Handler(deps api.Deps) http.Handler {
	mux := http.NewServeMux()
	api.New(mux, deps)
	mux.Handle(api.Prefix+"/", http.NotFoundHandler()) // unknown API paths are not client routes
	mux.Handle("/", web.Handler())
	return securityHeaders(sameOrigin(mux))
}

// Run opens the data directory and serves until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, version string) error {
	if err := os.MkdirAll(cfg.LogDir(), 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(cfg.LogDir(), "hako.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.MultiWriter(os.Stderr, logFile), nil)))

	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()

	lib := library.NewService(conn)
	runner := jobs.New(conn)
	opts := anime.Options{Library: lib, Bangumi: bangumi.New(version), Jobs: runner,
		PosterDir: cfg.PosterDir(), MediaDir: cfg.MediaDir()}
	if tools, err := media.FindTools(ctx); err != nil {
		slog.Warn("ffmpeg not found: only mp4 files will play", "err", err)
	} else {
		slog.Info("ffmpeg found", "path", tools.FFmpeg, "encoder", tools.Encoder)
		if opts.Streamer, err = media.NewStreamer(tools, cfg.StreamDir()); err != nil {
			return err
		}
		opts.Tools = tools
	}
	animeSvc := anime.NewService(conn, opts)
	shares := share.NewService(conn)
	resourceSvc := resources.NewService(conn, resources.Options{Library: lib, Jobs: runner, Shares: shares,
		CoverDir: cfg.CoverDir()})
	handler := Handler(api.Deps{
		Auth:      auth.NewService(conn),
		Library:   lib,
		Anime:     animeSvc,
		Jobs:      runner,
		Resources: resourceSvc,
		Shares:    shares,
		Version:   version,
	})

	// Background work stops before the database closes.
	bgCtx, stopBackground := context.WithCancel(ctx)
	var background sync.WaitGroup
	defer func() { stopBackground(); background.Wait() }()
	background.Go(func() {
		// An interrupted job is left running and resumes on the next start.
		if err := runner.Run(bgCtx); err != nil {
			slog.Error("job runner stopped", "err", err)
		}
	})
	background.Go(func() { resourceSvc.RunCleanup(bgCtx) })
	if opts.Streamer != nil {
		background.Go(func() { opts.Streamer.Run(bgCtx) })
	}
	// Episodes imported before ffmpeg was there, or before this version,
	// get their thumbnails and storyboards now.
	if err := animeSvc.EnqueueAnalysis(ctx, 0); err != nil {
		slog.Warn("analysis not queued", "err", err)
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Addr, err)
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	slog.Info("hako started", "version", version, "addr", ln.Addr().String(), "data", cfg.DataDir)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	slog.Info("hako stopped")
	return nil
}
