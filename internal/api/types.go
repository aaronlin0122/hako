package api

import (
	"time"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
)

// User is an account as the web client sees it.
type User struct {
	ID               int64      `json:"id"`
	Username         string     `json:"username"`
	DisplayName      string     `json:"displayName"`
	Role             string     `json:"role" enum:"admin,friend"`
	CanWatchAnime    bool       `json:"canWatchAnime"`
	CanUpload        bool       `json:"canUpload"`
	UploadQuotaBytes int64      `json:"uploadQuotaBytes" doc:"0 means no limit"`
	Disabled         bool       `json:"disabled"`
	CreatedAt        time.Time  `json:"createdAt"`
	LastLoginAt      *time.Time `json:"lastLoginAt,omitempty"`
}

func toUser(u *auth.User) User {
	return User{
		ID:               u.ID,
		Username:         u.Username,
		DisplayName:      u.DisplayName,
		Role:             u.Role,
		CanWatchAnime:    u.CanWatchAnime,
		CanUpload:        u.CanUpload,
		UploadQuotaBytes: u.UploadQuotaBytes,
		Disabled:         u.Disabled,
		CreatedAt:        u.CreatedAt,
		LastLoginAt:      u.LastLoginAt,
	}
}

// Permissions are what an invite grants.
type Permissions struct {
	CanWatchAnime    bool  `json:"canWatchAnime"`
	CanUpload        bool  `json:"canUpload"`
	UploadQuotaBytes int64 `json:"uploadQuotaBytes" minimum:"0" doc:"0 means no limit"`
}

func toPermissions(p auth.Permissions) Permissions {
	return Permissions{CanWatchAnime: p.CanWatchAnime, CanUpload: p.CanUpload, UploadQuotaBytes: p.UploadQuotaBytes}
}

// Invite is a pending invite link.
type Invite struct {
	ID          int64       `json:"id"`
	Note        string      `json:"note"`
	Permissions Permissions `json:"permissions"`
	CreatedBy   string      `json:"createdBy"`
	CreatedAt   time.Time   `json:"createdAt"`
	ExpiresAt   time.Time   `json:"expiresAt"`
}

func toInvite(i *auth.Invite) Invite {
	return Invite{
		ID:          i.ID,
		Note:        i.Note,
		Permissions: toPermissions(i.Permissions),
		CreatedBy:   i.CreatedBy,
		CreatedAt:   i.CreatedAt,
		ExpiresAt:   i.ExpiresAt,
	}
}

// Library describes the media library root.
type Library struct {
	Configured bool     `json:"configured"`
	Root       string   `json:"root"`
	Folders    []string `json:"folders" doc:"The folders under the root, one for each kind of content"`
	FreeBytes  uint64   `json:"freeBytes" doc:"Free space on the root's volume; 0 if unknown"`
	Missing    bool     `json:"missing" doc:"The root is not a folder there: a drive not plugged in, or the folder moved"`
}

func toLibrary(s library.Status) Library {
	return Library{
		Configured: s.Configured, Root: s.Root, Folders: library.Folders,
		FreeBytes: s.FreeBytes, Missing: s.Missing,
	}
}
