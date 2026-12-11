package api

import (
	"context"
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
	Copies    []BackupCopy `json:"copies" doc:"Newest first"`
	Running   bool         `json:"running"`
	LastTry   *time.Time   `json:"lastTry,omitempty" doc:"When the last backup was attempted since hako started"`
	LastError *Failure     `json:"lastError,omitempty" doc:"Why the last attempt failed"`
	SameDisk  bool         `json:"sameDisk" doc:"The folder is on the same physical disk as hako's data or the library"`
	Free      uint64       `json:"free" doc:"Bytes free where the folder is"`
	LowSpace  bool         `json:"lowSpace" doc:"The next copy may not fit"`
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
	out := Backup{Dir: st.Dir, Copies: []BackupCopy{}, Running: st.Running, LastError: failure(st.LastError),
		SameDisk: st.SameDisk, Free: st.Free, LowSpace: st.LowSpace}
	for _, c := range st.Copies {
		out.Copies = append(out.Copies, BackupCopy{Name: c.Name, Kind: c.Kind, At: c.At, Size: c.Size})
	}
	if !st.LastTry.IsZero() {
		out.LastTry = &st.LastTry
	}
	return out
}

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
		if _, err := s.deps.Backup.Snapshot(ctx, backup.Manual); err != nil {
			return nil, toHTTP(err)
		}
		return &backupOutput{Body: toBackup(s.deps.Backup.Status(ctx))}, nil
	})
}
