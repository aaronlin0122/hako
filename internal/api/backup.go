package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/backup"
)

// BackupCopy is one backup of the database.
type BackupCopy struct {
	Name string    `json:"name" doc:"Its folder's name"`
	Kind string    `json:"kind" enum:"daily,manual,update" doc:"What made it"`
	At   time.Time `json:"at"`
	Size int64     `json:"size" doc:"Bytes"`
}

// Backup is where backups go, the copies there and how the last one went.
type Backup struct {
	Dir       string       `json:"dir" doc:"The chosen folder; empty when backups are off"`
	HeldDir   string       `json:"heldDir,omitempty" doc:"While backups are off after a restore of a copy made on another computer: the folder they went to there, to choose again"`
	Copies    []BackupCopy `json:"copies" doc:"Newest first"`
	Running   bool         `json:"running"`
	LastTry   *time.Time   `json:"lastTry,omitempty" doc:"When the last backup was attempted since hako started"`
	LastError *Failure     `json:"lastError,omitempty" doc:"Why the last attempt failed"`
	SameDisk  bool         `json:"sameDisk" doc:"The folder is on the same physical disk as hako's data or the library"`
	Free      uint64       `json:"free" doc:"Bytes free where the folder is"`
	LowSpace  bool         `json:"lowSpace" doc:"The next copy may not fit"`
	// The last restore, one that failed at this start, or one waiting for
	// the next start.
	Restored       *BackupRestored `json:"restored,omitempty"`
	RestoreError   *Failure        `json:"restoreError,omitempty"`
	RestorePending bool            `json:"restorePending"`
	Resources      BackupResources `json:"resources"`
	Passphrase     bool            `json:"passphrase" doc:"A backup password is set: the copies made since can be restored on another computer"`
}

// BackupResources is the copy of the resource files kept in the backup folder.
type BackupResources struct {
	On      bool       `json:"on" doc:"The resource files are copied there after each backup"`
	Running bool       `json:"running"`
	Synced  *time.Time `json:"synced,omitempty" doc:"When the copy last caught up"`
	Error   *Failure   `json:"error,omitempty" doc:"Why the last copy failed"`
}

type backupResourcesInput struct {
	Body struct {
		On bool `json:"on"`
	}
}

// BackupRestored is the last restore.
type BackupRestored struct {
	Name  string    `json:"name" doc:"The copy that was restored"`
	At    time.Time `json:"at"`
	Aside string    `json:"aside" doc:"The folder that keeps the files it replaced"`
}

type restoreInput struct {
	Body struct {
		Name       string `json:"name" maxLength:"100" doc:"The copy's folder name"`
		Passphrase string `json:"passphrase,omitempty" maxLength:"1024" doc:"The backup password, for a copy made on another computer"`
	}
}

type backupPassphraseInput struct {
	Body struct {
		Passphrase string `json:"passphrase" minLength:"1" maxLength:"1024"`
	}
}

type restoreOutput struct {
	Body struct {
		Restarting bool `json:"restarting" doc:"hako restarts to restore it; otherwise it waits for hako to be started again"`
	}
}

type backupOutput struct {
	Body Backup
}

type backupDirInput struct {
	Body struct {
		Dir string `json:"dir" maxLength:"1000" doc:"An absolute folder; empty turns backups off"`
	}
}

func toBackup(st backup.Status) Backup {
	out := Backup{Dir: st.Dir, HeldDir: st.HeldDir, Copies: []BackupCopy{}, Running: st.Running, LastError: failure(st.LastError),
		SameDisk: st.SameDisk, Free: st.Free, LowSpace: st.LowSpace}
	for _, c := range st.Copies {
		out.Copies = append(out.Copies, BackupCopy{Name: c.Name, Kind: c.Kind, At: c.At, Size: c.Size})
	}
	out.RestoreError, out.RestorePending = failure(st.RestoreError), st.RestorePending
	out.Passphrase = st.Passphrase
	if r := st.Restored; r != nil {
		out.Restored = &BackupRestored{Name: r.Name, At: r.At, Aside: r.Aside}
	}
	if !st.LastTry.IsZero() {
		out.LastTry = &st.LastTry
	}
	r := st.Resources
	out.Resources = BackupResources{On: r.On, Running: r.Running, Error: failure(r.Error)}
	if !r.Synced.IsZero() {
		out.Resources.Synced = &r.Synced
	}
	return out
}

// restartGiveUp is how long a restore waits to be stopped for, past the
// ten minutes the restart waits for the stop.
const restartGiveUp = 15 * time.Minute

func (s *server) registerBackup() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getBackup",
		Method:      http.MethodGet,
		Path:        "/admin/backup",
		Summary:     "Where the database is backed up, the copies there and how the last one went",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*backupOutput, error) {
		return &backupOutput{Body: toBackup(s.deps.Backup.Status(ctx))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setBackupDir",
		Method:      http.MethodPut,
		Path:        "/admin/backup",
		Summary:     "Choose the folder backups go to, or turn them off",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *backupDirInput) (*backupOutput, error) {
		st, err := s.deps.Backup.SetDir(ctx, in.Body.Dir)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &backupOutput{Body: toBackup(st)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "runBackup",
		Method:      http.MethodPost,
		Path:        "/admin/backup/run",
		Summary:     "Back up the database now",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*backupOutput, error) {
		// The copy goes on if the page is closed: a cut-short one would be
		// recorded as a failed backup.
		if _, err := s.deps.Backup.Snapshot(context.WithoutCancel(ctx), backup.Manual); err != nil {
			return nil, toHTTP(err)
		}
		s.deps.Backup.MirrorLater(ctx)
		return &backupOutput{Body: toBackup(s.deps.Backup.Status(ctx))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setBackupResources",
		Method:      http.MethodPut,
		Path:        "/admin/backup/resources",
		Summary:     "Copy the resource files to the backup folder after each backup, or stop",
		Description: "Turning it on starts a copy now. Files removed from hako are kept aside there for 30 days.",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *backupResourcesInput) (*backupOutput, error) {
		if err := s.deps.Backup.SetMirror(ctx, in.Body.On); err != nil {
			return nil, toHTTP(err)
		}
		return &backupOutput{Body: toBackup(s.deps.Backup.Status(ctx))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setBackupPassphrase",
		Method:      http.MethodPut,
		Path:        "/admin/backup/passphrase",
		Summary:     "Set the backup password, which lets copies be restored on another computer",
		Description: "The secret key, sealed with the password, goes into every copy made from now on; " +
			"one is made now when a backup folder is chosen.",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *backupPassphraseInput) (*backupOutput, error) {
		if err := s.deps.Backup.SetPassphrase(ctx, in.Body.Passphrase); err != nil {
			return nil, toHTTP(err)
		}
		// A copy that carries it, made now rather than at the next daily
		// one, after the copy being made if there is one. How it went shows
		// as the last backup's.
		if s.deps.Backup.Dir(ctx) != "" {
			go func() {
				ctx := context.WithoutCancel(ctx)
				for {
					_, err := s.deps.Backup.Snapshot(ctx, backup.Manual)
					if !errors.Is(err, backup.ErrBusy) {
						return
					}
					time.Sleep(5 * time.Second)
				}
			}()
		}
		return &backupOutput{Body: toBackup(s.deps.Backup.Status(ctx))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "removeBackupPassphrase",
		Method:      http.MethodDelete,
		Path:        "/admin/backup/passphrase",
		Summary:     "Remove the backup password: copies made from now on restore only on this computer",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*backupOutput, error) {
		if err := s.deps.Backup.SetPassphrase(ctx, ""); err != nil {
			return nil, toHTTP(err)
		}
		return &backupOutput{Body: toBackup(s.deps.Backup.Status(ctx))}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "restoreBackup",
		Method:      http.MethodPost,
		Path:        "/admin/backup/restore",
		Summary:     "Restore a copy at the next start, and restart now where hako can",
		Description: "The database, secret key and certificates are put back as they were in the copy; " +
			"the files they replace are kept in a folder beside the database.",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *restoreInput) (*restoreOutput, error) {
		if err := s.deps.Backup.ScheduleRestore(ctx, in.Body.Name, in.Body.Passphrase); err != nil {
			return nil, toHTTP(err)
		}
		out := &restoreOutput{}
		if restart := s.deps.Restart; restart != nil {
			out.Body.Restarting = true
			// After the answer has gone out.
			go func() {
				time.Sleep(500 * time.Millisecond)
				err := restart()
				if err == nil {
					// The restart runs apart and gives up on a stop that
					// takes over ten minutes, telling no one: still here
					// past that, this hako was not stopped.
					time.Sleep(restartGiveUp)
					err = errors.New("hako was not stopped")
				}
				// Not left for whenever hako next starts, days later
				// perhaps, over what changed meanwhile: the page waiting
				// for the restart shows it failed.
				slog.Error("restart for the restore failed", "err", err)
				if err := s.deps.Backup.CancelPending(); err != nil {
					slog.Error("restore not forgotten after its restart failed", "err", err)
				}
				s.deps.Backup.NoteRestoreFailed(backup.ErrRestartFailed)
			}()
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "cancelRestore",
		Method:        http.MethodDelete,
		Path:          "/admin/backup/restore",
		Summary:       "Forget a restore that waits for the next start",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, toHTTP(s.deps.Backup.CancelPending())
	})
}
