package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/ffmpeg"
	"github.com/aaronlin0122/hako/internal/library"
)

// Attention is something only the admin can deal with.
type Attention struct {
	Kind string `json:"kind" enum:"library_missing,reviews_waiting,jobs_failed,library_low_space,data_low_space,backup_off,backup_held,backup_failed,backup_overdue,backup_low_space,backup_resources_failed,update_available,update_token_needed,update_token_expiring,ffmpeg_failed,cert_overdue"`
	// Count is the number of uploads to review, or of failed jobs.
	Count int `json:"count,omitempty"`
	// Path is the library folder that is not there, for library_missing.
	Path string `json:"path,omitempty"`
	// FreeBytes is what is left on the library's disk, for
	// library_low_space, or on hako's own, for data_low_space.
	FreeBytes uint64 `json:"freeBytes,omitempty"`
	// Version is the new version, for update_available.
	Version string `json:"version,omitempty"`
	// Date is when the token expires, or the last backup was made.
	Date *time.Time `json:"date,omitempty"`
	// Error is what failed, for backup_failed, backup_resources_failed and ffmpeg_failed.
	Error *Failure `json:"error,omitempty"`
}

type attentionOutput struct {
	Body struct {
		Items []Attention `json:"items"`
	}
}

// backupOverdue is how old the newest backup may get before the admin is
// told: a day, and some slack for a PC that was off at 4:00.
const backupOverdue = 48 * time.Hour

// libraryLowSpace is how little free space on the library's disk makes the
// admin be told: about one season of anime, or a few large uploads.
const libraryLowSpace = 20 << 30

// dataLowSpace is how little free space on the disk of hako's own folder
// makes the admin be told. That is usually the system drive, where the
// pages made to read manga online and the video previews grow with the
// library, and Windows needs room to update.
const dataLowSpace = 10 << 30

func (s *server) attention(ctx context.Context) ([]Attention, error) {
	items := []Attention{}
	lib, err := s.deps.Library.Status(ctx)
	if err != nil {
		return nil, err
	}
	if lib.Configured && lib.Missing {
		items = append(items, Attention{Kind: "library_missing", Path: lib.Root})
	}
	waiting, err := s.deps.Resources.CountPending(ctx)
	if err != nil {
		return nil, err
	}
	if waiting > 0 {
		items = append(items, Attention{Kind: "reviews_waiting", Count: waiting})
	}
	failed, err := s.deps.Jobs.CountFailed(ctx)
	if err != nil {
		return nil, err
	}
	if failed > 0 {
		items = append(items, Attention{Kind: "jobs_failed", Count: failed})
	}

	if lib.Configured && lib.FreeBytes > 0 && lib.FreeBytes < libraryLowSpace {
		items = append(items, Attention{Kind: "library_low_space", FreeBytes: lib.FreeBytes})
	}
	if free, ok := s.dataLowSpace(lib); ok {
		items = append(items, Attention{Kind: "data_low_space", FreeBytes: free})
	}

	b := s.deps.Backup.Status(ctx)
	switch {
	case b.Dir == "" && b.HeldDir != "":
		items = append(items, Attention{Kind: "backup_held"})
	case b.Dir == "":
		items = append(items, Attention{Kind: "backup_off"})
	case b.LastError != nil:
		items = append(items, Attention{Kind: "backup_failed", Error: failure(b.LastError)})
	case len(b.Copies) > 0 && time.Since(b.Copies[0].At) > backupOverdue:
		items = append(items, Attention{Kind: "backup_overdue", Date: &b.Copies[0].At})
	}
	if b.LowSpace {
		items = append(items, Attention{Kind: "backup_low_space"})
	}
	if b.Dir != "" && b.Resources.On && b.Resources.Error != nil {
		items = append(items, Attention{Kind: "backup_resources_failed", Error: failure(b.Resources.Error)})
	}

	if s.deps.Update != nil {
		u := s.deps.Update.Status(ctx)
		switch {
		case u.TokenNeeded:
			items = append(items, Attention{Kind: "update_token_needed"})
		case u.TokenExpiring(time.Now()):
			items = append(items, Attention{Kind: "update_token_expiring", Date: &u.TokenExpires})
		}
		if u.Update {
			items = append(items, Attention{Kind: "update_available", Version: u.Latest})
		}
	}
	if s.deps.Public != nil {
		if n := s.deps.Public.Status(ctx); n.Host != "" && n.CertOverdue {
			items = append(items, Attention{Kind: "cert_overdue", Date: &n.CertExpires})
		}
	}
	if s.deps.FFmpeg != nil {
		if f := s.deps.FFmpeg.Status(); f.State == ffmpeg.Failed {
			items = append(items, Attention{Kind: "ffmpeg_failed", Error: failure(f.Error)})
		}
	}
	return items, nil
}

// dataLowSpace reports what is left on the disk of hako's own folder when
// it runs low, unless the library shares that disk and says so already.
func (s *server) dataLowSpace(lib library.Status) (uint64, bool) {
	if s.deps.DataDir == "" {
		return 0, false
	}
	free, err := disk.Free(s.deps.DataDir)
	if err != nil || free == 0 || free >= dataLowSpace {
		return 0, false
	}
	if lib.Configured && !lib.Missing {
		if same, err := disk.SameVolume(s.deps.DataDir, lib.Root); err == nil && same {
			return 0, false
		}
	}
	return free, true
}

type dataFolderOutput struct {
	Body struct {
		Path string `json:"path" doc:"hako's own folder: the database, logs, and the pages and previews made from the library"`
		// FreeBytes is 0 when the system does not say.
		FreeBytes uint64 `json:"freeBytes" doc:"Space left on its disk"`
	}
}

func (s *server) registerAttention() {
	huma.Register(s.api, huma.Operation{
		OperationID: "getDataFolder",
		Method:      http.MethodGet,
		Path:        "/admin/data-folder",
		Summary:     "Where hako keeps its own files, and the space left there",
		Tags:        []string{"admin"},
		Middlewares: huma.Middlewares{s.requireAdmin},
	}, func(ctx context.Context, _ *struct{}) (*dataFolderOutput, error) {
		out := &dataFolderOutput{}
		out.Body.Path = s.deps.DataDir
		if s.deps.DataDir != "" {
			out.Body.FreeBytes, _ = disk.Free(s.deps.DataDir)
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getAttention",
		Method:      http.MethodGet,
		Path:        "/admin/attention",
		Summary:     "What needs the admin: failed jobs, backups, updates",
		Tags:        []string{"admin"},
		Middlewares: huma.Middlewares{s.requireAdmin},
	}, func(ctx context.Context, _ *struct{}) (*attentionOutput, error) {
		items, err := s.attention(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &attentionOutput{}
		out.Body.Items = items
		return out, nil
	})
}
