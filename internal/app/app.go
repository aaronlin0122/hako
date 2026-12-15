// Package app wires hako's services together and runs the HTTP server.
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/aaronlin0122/hako/internal/activity"
	"github.com/aaronlin0122/hako/internal/anime"
	"github.com/aaronlin0122/hako/internal/api"
	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/backup"
	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/config"
	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/ffmpeg"
	"github.com/aaronlin0122/hako/internal/files"
	"github.com/aaronlin0122/hako/internal/inbox"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/lockdown"
	"github.com/aaronlin0122/hako/internal/manga"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/music"
	"github.com/aaronlin0122/hako/internal/presence"
	"github.com/aaronlin0122/hako/internal/publicnet"
	"github.com/aaronlin0122/hako/internal/resources"
	"github.com/aaronlin0122/hako/internal/secret"
	"github.com/aaronlin0122/hako/internal/setup"
	"github.com/aaronlin0122/hako/internal/share"
	"github.com/aaronlin0122/hako/internal/tmdb"
	"github.com/aaronlin0122/hako/internal/update"
	"github.com/aaronlin0122/hako/internal/winsvc"
	"github.com/aaronlin0122/hako/web"
)

// Handler builds the full HTTP handler: the API under /api and the web app
// everywhere else.
func Handler(deps api.Deps) http.Handler {
	mux := http.NewServeMux()
	api.New(mux, deps)
	mux.Handle(api.Prefix+"/", http.NotFoundHandler()) // unknown API paths are not client routes
	mux.Handle("/", api.StallGuarded(web.Handler(api.Previews(deps))))
	return httpsFromInternet(deps.Public, securityHeaders(sameOrigin(mux)))
}

// ErrDataDirInUse: another hako runs on the data folder.
var ErrDataDirInUse = errors.New("another hako is running on it")

// HoldDataDir keeps any other hako off dataDir until the returned closer
// is closed: one running hako, or a restore putting files in place.
func HoldDataDir(dataDir string) (io.Closer, error) {
	return holdFile(filepath.Join(dataDir, "hako.lock"))
}

// Run opens the data directory and serves until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, version string) error {
	// The web port first, answering that hako is starting: what comes
	// before the site is up can take minutes the first time after an
	// update, and whoever waits for it can tell.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Addr, err)
	}
	site := newSite(version)
	srv := newServer(ctx, site)
	defer srv.Close() // after a failed start; a stop has shut it down already
	errc := make(chan error, 2)
	go func() { errc <- srv.Serve(ln) }()

	// Private before anything is written in it, and from the start when it
	// is new: a link another account left there could send even the log
	// elsewhere.
	removed, lockErr := lockdown.Folder(cfg.DataDir)
	if errors.Is(lockErr, lockdown.ErrForeign) {
		return fmt.Errorf("data folder %s: %w", cfg.DataDir, lockErr)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return err
	}
	// One hako to a data folder: a second would run the same jobs on the
	// same files.
	held, err := HoldDataDir(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("data folder %s: %w", cfg.DataDir, err)
	}
	defer held.Close()
	if err := os.MkdirAll(cfg.LogDir(), 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(cfg.LogDir(), "hako.log")
	keyErr := scrubKeys(logPath)
	logFile, err := openLog(logPath, logLimit)
	if err != nil {
		return err
	}
	defer logFile.Close()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.MultiWriter(os.Stderr, logFile), nil)))
	if len(removed) > 0 {
		slog.Warn("data folder: removed links another account put there", "items", removed)
	}
	if keyErr != nil {
		slog.Warn("old logs: TMDB keys could not be blanked out", "err", keyErr)
	}
	if lockErr != nil {
		slog.Error("data folder not made private", "err", lockErr)
	}

	// A restore the admin chose replaces the database before it is opened.
	restored, restoreErr := backup.ApplyPending(cfg.DataDir, cfg.CertDir(), cfg.CoverDir())
	if restoreErr != nil {
		slog.Error("backup not restored", "err", restoreErr)
		// New ones would be made, and the site would ask to be set up
		// again, while the real ones wait aside.
		if backup.LiveMissing(cfg.DataDir) {
			return fmt.Errorf("a restore failed and the database or its key is not in %s; look in its %s* folders: %w",
				cfg.DataDir, backup.AsidePrefix, restoreErr)
		}
	}

	conn, err := db.Connect(cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()
	box, err := secret.OpenBox(cfg.DataDir)
	if err != nil {
		return err
	}
	lib := library.NewService(conn)
	backups := backup.New(backup.Options{DB: conn, DataDir: cfg.DataDir, CertDir: cfg.CertDir(), CoverDir: cfg.CoverDir(), Box: box,
		Library: func(ctx context.Context) string {
			st, _ := lib.Status(ctx)
			return st.Root
		}})
	// A newer hako copies the database before it changes it.
	behind, err := db.Behind(conn)
	if err != nil {
		return err
	}
	if behind {
		if err := backups.BeforeUpdate(ctx); err != nil {
			slog.Warn("database not copied before the update changes it", "err", err)
		}
	}
	if err := db.Migrate(conn); err != nil {
		return err
	}

	runner := jobs.New(conn)
	// A job a crash left running resumes now, or fails if it keeps
	// crashing hako.
	if err := runner.Recover(ctx); err != nil {
		slog.Error("interrupted jobs not queued again", "err", err)
	}
	tmdbClient := tmdb.New(conn, box)
	opts := anime.Options{Library: lib, Bangumi: bangumi.New(version), Jobs: runner, TMDB: tmdbClient,
		PosterDir: cfg.PosterDir(), BackdropDir: cfg.BackdropDir(), MediaDir: cfg.MediaDir()}
	if tools, err := media.FindTools(ctx); err != nil {
		slog.Warn("ffmpeg not found: only mp4 files will play until it is installed", "err", err)
	} else {
		slog.Info("ffmpeg found", "path", tools.FFmpeg, "encoder", tools.Encoder)
		if opts.Streamer, err = media.NewStreamer(tools, cfg.StreamDir()); err != nil {
			return err
		}
		opts.Tools = tools
	}
	animeSvc := anime.NewService(conn, opts)

	if restored != nil {
		if err := backups.NoteRestored(ctx, restored); err != nil {
			slog.Warn("restore not noted", "err", err)
		}
	}
	if restoreErr != nil {
		backups.NoteRestoreFailed(restoreErr)
	}
	if err := backups.HoldMovedDir(ctx); err != nil {
		slog.Error("backups not held back after a restore from another computer", "err", err)
	}
	// Before anything reads the library: a library from before each kind
	// had its own folder moves to the new layout, the database copied first
	// when there is a backup folder.
	if lib.Pending(ctx) {
		if err := backups.BeforeUpdate(ctx); err != nil {
			slog.Warn("database not copied before arranging the library", "err", err)
		}
	}
	if err := lib.Arrange(ctx); err != nil {
		slog.Error("library not fully arranged", "err", err)
	}

	// Background work stops before the database closes.
	bgCtx, stopBackground := context.WithCancel(ctx)
	var background sync.WaitGroup
	defer func() { stopBackground(); background.Wait() }()

	// On Windows hako keeps ffmpeg next to hako.exe itself. Elsewhere it
	// uses what is installed.
	var ffmpegMgr *ffmpeg.Manager
	var updater *update.Manager
	present := presence.New()
	// restartNow restarts hako as it is, for a restore to take place; nil
	// where hako cannot restart itself.
	var restartNow func() error
	if runtime.GOOS == "windows" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		// A detached hako restarts the service on the new file.
		restart := func(previous string) error {
			return winsvc.Detach(exe, "service", "restart", "--previous", previous)
		}
		setup.NoteVersion(version)
		restartNow = func() error { return restart("") }
		updater = update.New(update.Options{Current: version, Exe: exe, DB: conn, Box: box, Restart: restart,
			Active: present.Active,
			Prepare: func(ctx context.Context) error {
				// Before migrations change it; no folder, no copy.
				if backups.Dir(ctx) == "" {
					return nil
				}
				_, err := backups.Snapshot(ctx, backup.Update)
				return err
			},
			Check: func(ctx context.Context, path, tag string) error {
				ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				defer cancel()
				out, err := exec.CommandContext(ctx, path, "version").Output()
				if err != nil {
					return err
				}
				if got := strings.TrimSpace(string(out)); got != tag {
					return fmt.Errorf("it says it is %q", got)
				}
				return nil
			}})
		background.Go(func() { updater.Run(bgCtx) })
		ffmpegMgr = ffmpeg.New(ffmpeg.Options{Dir: filepath.Dir(exe), StateFile: cfg.FFmpegState(),
			WorkDir: cfg.DownloadDir(), Installed: func() {
				// An update replaces the files in place; only a first install
				// has anything to start.
				if animeSvc.HasTools() {
					return
				}
				tools, err := media.FindTools(bgCtx)
				if err != nil {
					slog.Error("installed ffmpeg not usable", "err", err)
					return
				}
				st, err := media.NewStreamer(tools, cfg.StreamDir())
				if err != nil {
					slog.Error("stream cache not usable", "err", err)
					return
				}
				background.Go(func() { st.Run(bgCtx) })
				animeSvc.UseTools(tools, st)
				slog.Info("ffmpeg in use", "path", tools.FFmpeg, "encoder", tools.Encoder)
				if err := animeSvc.EnqueueAnalysis(bgCtx, 0); err != nil {
					slog.Warn("analysis not queued", "err", err)
				}
			}})
		background.Go(func() { ffmpegMgr.Run(bgCtx) })
	}
	shares := share.NewService(conn, box)
	resourceSvc := resources.NewService(conn, resources.Options{Library: lib, Jobs: runner, Shares: shares,
		CoverDir: cfg.CoverDir()})
	// Volumes are opened in a process of their own: one made to exhaust
	// memory must not take hako down.
	self, err := os.Executable()
	if err != nil {
		return err
	}
	musicSvc := music.NewService(conn, lib)
	mangaSvc := manga.NewService(conn, manga.Options{Library: lib, Bangumi: opts.Bangumi, Jobs: runner,
		Uploads:  resourceSvc,
		CoverDir: cfg.MangaCoverDir(), OldViewDir: cfg.OldMangaPageDir(), ViewExe: self})
	public, err := publicnet.New(ctx, conn, publicnet.Options{CertDir: cfg.CertDir(), Box: box})
	if err != nil {
		return err
	}
	authSvc := auth.NewService(conn, box)
	log := activity.NewService(conn)
	handler := Handler(api.Deps{
		Presence:  present,
		Auth:      authSvc,
		Activity:  log,
		Library:   lib,
		Anime:     animeSvc,
		Manga:     mangaSvc,
		Music:     musicSvc,
		Jobs:      runner,
		Resources: resourceSvc,
		Files: files.NewService(conn, files.Options{Library: lib, Resources: resourceSvc, Anime: animeSvc,
			Manga: mangaSvc, Music: musicSvc, Jobs: runner}),
		Inbox:   inbox.NewService(conn, lib),
		Shares:  shares,
		Public:  public,
		FFmpeg:  ffmpegMgr,
		Update:  updater,
		TMDB:    tmdbClient,
		Backup:  backups,
		Restart: restartNow,
		Version: version,
		DataDir: cfg.DataDir,
	})

	background.Go(func() {
		// Lists the made views: done before the jobs run, which it
		// queues, but not before the site answers.
		if err := mangaSvc.Recheck(bgCtx); err != nil && bgCtx.Err() == nil {
			slog.Warn("manga pages not checked", "err", err)
		}
		runner.Run(bgCtx)
	})
	background.Go(func() {
		if err := mangaSvc.MovePages(bgCtx); err != nil && bgCtx.Err() == nil {
			slog.Warn("manga pages not moved to the library", "err", err)
		}
	})
	background.Go(func() { resourceSvc.RunCleanup(bgCtx) })
	background.Go(func() { backups.Run(bgCtx) })
	background.Go(func() { animeSvc.RunRefresh(bgCtx) })
	background.Go(func() { dailyUpkeep(bgCtx, conn, authSvc, log, runner, animeSvc) })
	if opts.Streamer != nil {
		background.Go(func() { opts.Streamer.Run(bgCtx) })
	}
	// Episodes imported before ffmpeg was there, or before this version,
	// get their thumbnails and storyboards now.
	if err := animeSvc.EnqueueAnalysis(ctx, 0); err != nil {
		slog.Warn("analysis not queued", "err", err)
	}

	site.set(handler)
	slog.Info("hako started", "version", version, "addr", ln.Addr().String(), "data", cfg.DataDir)

	// The public address. If the port cannot be opened, hako still runs
	// at home and the settings page says why friends cannot connect.
	tlsSrv := newServer(ctx, handler)
	if cfg.HTTPSAddr != "" {
		tlsSrv.TLSConfig = public.TLSConfig()
		if tlsLn, err := net.Listen("tcp", cfg.HTTPSAddr); err != nil {
			slog.Warn("https port not opened", "addr", cfg.HTTPSAddr, "err", err)
			public.SetListenError(publicnet.ErrPortUnavailable.With("addr", cfg.HTTPSAddr, "error", err.Error()))
		} else {
			slog.Info("https listening", "addr", tlsLn.Addr().String(), "host", public.Host())
			go func() { errc <- tlsSrv.ServeTLS(limitPerAddress(tlsLn, perAddressConns, publicConns), "", "") }()
			go public.Prefetch()
		}
	} else {
		public.SetListenError(publicnet.ErrHTTPSOff)
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Both servers stop, and no request is still running when the
	// database closes: one that outlasts the wait is cut off.
	var errs []error
	for _, s := range []*http.Server{srv, tlsSrv} {
		if err := s.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs = append(errs, err, s.Close())
		}
	}
	slog.Info("hako stopped")
	return errors.Join(errs...)
}

// newServer serves h. Requests end with ctx, the program's: a stream to a
// friend stops at shutdown instead of holding it up. An HTTP/2 client that
// stops reading, or answering pings, is let go, as stallGuard lets go of
// one on HTTP/1: a few could otherwise hold every connection the internet
// gets.
func newServer(ctx context.Context, h http.Handler) *http.Server {
	return &http.Server{
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		HTTP2: &http.HTTP2Config{
			// Requests at once on one connection: with the cap on
			// connections an address may hold, what one stranger can ask
			// of hako at a time.
			MaxConcurrentStreams: 32,
			WriteByteTimeout:     time.Minute,
			SendPingTimeout:      30 * time.Second,
			PingTimeout:          15 * time.Second,
		},
		ErrorLog: newServerLog(),
	}
}

// dailyUpkeep drops old access log entries, stale login failures, expired
// sessions, long finished jobs, the caches of removed episodes and fonts no
// episode uses any more, and lets SQLite tune its planner, once at start
// and then every day.
func dailyUpkeep(ctx context.Context, conn *sql.DB, authSvc *auth.Service, log *activity.Service, runner *jobs.Runner, animeSvc *anime.Service) {
	for {
		// First: a new or restored database has no statistics yet, and some
		// pages take a second each without them.
		if err := db.Optimize(ctx, conn); err != nil {
			slog.Warn("database not optimized", "err", err)
		}
		if err := runner.Prune(ctx); err != nil {
			slog.Warn("finished jobs not pruned", "err", err)
		}
		if err := log.Prune(ctx); err != nil {
			slog.Warn("access log not pruned", "err", err)
		}
		if err := authSvc.ForgetExpired(ctx); err != nil {
			slog.Warn("login failures and sessions not pruned", "err", err)
		}
		if err := animeSvc.PruneCaches(ctx); err != nil {
			slog.Warn("caches of removed episodes not removed", "err", err)
		}
		if err := animeSvc.PruneFonts(time.Now()); err != nil {
			slog.Warn("unused fonts not removed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}
