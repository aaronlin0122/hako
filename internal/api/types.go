package api

import (
	"time"

	"github.com/aaronlin0122/hako/internal/auth"
	"github.com/aaronlin0122/hako/internal/library"
)

// User is an account as the web client sees it.
type User struct {
	ID          int64       `json:"id"`
	Username    string      `json:"username"`
	DisplayName string      `json:"displayName"`
	Role        string      `json:"role" enum:"admin,friend"`
	Permissions Permissions `json:"permissions" doc:"What a friend may do; the admin may do everything whatever these say"`
	BlurR18     bool        `json:"blurR18" doc:"The user blurs the covers of what is marked R18 until they point at or tap one"`
	Disabled    bool        `json:"disabled"`
	CreatedAt   time.Time   `json:"createdAt"`
	LastLoginAt *time.Time  `json:"lastLoginAt,omitempty"`
}

func toUser(u *auth.User) User {
	return User{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Permissions: toPermissions(u.Permissions),
		BlurR18:     u.BlurR18,
		Disabled:    u.Disabled,
		CreatedAt:   u.CreatedAt,
		LastLoginAt: u.LastLoginAt,
	}
}

// Permissions are what a role grants, and what a friend may do by their
// roles together.
type Permissions struct {
	Anime            string `json:"anime" enum:"none,view,download" doc:"Watch on the site; download the files too"`
	Resources        string `json:"resources" enum:"none,view,download" doc:"Browse on the site; download the files too"`
	Manga            string `json:"manga" enum:"none,view,download" doc:"Read on the site; download the files too"`
	Music            string `json:"music" enum:"none,view,download" doc:"Listen on the site; download the files too"`
	R18              bool   `json:"r18" doc:"Sees what is marked R18"`
	CanUpload        bool   `json:"canUpload"`
	UploadQuotaBytes int64  `json:"uploadQuotaBytes" minimum:"0" doc:"0 means no limit"`
	CanOrganize      bool   `json:"canOrganize" doc:"Makes folders, renames, moves and sets categories in their own uploads"`
	CanTrash         bool   `json:"canTrash" doc:"Deletes their own uploads to the trash"`
	SkipReview       bool   `json:"skipReview" doc:"Their uploads are published without review"`
	CanShare         bool   `json:"canShare" doc:"Makes share links to their own uploads"`
}

// accessNames are auth.Access's levels as the API names them.
var accessNames = [...]string{auth.AccessNone: "none", auth.AccessView: "view", auth.AccessDownload: "download"}

func accessName(a auth.Access) string {
	if !a.Valid() {
		return accessNames[auth.AccessNone]
	}
	return accessNames[a]
}

func parseAccess(name string) auth.Access {
	for a, n := range accessNames {
		if n == name {
			return auth.Access(a)
		}
	}
	return auth.AccessNone
}

func toPermissions(p auth.Permissions) Permissions {
	return Permissions{Anime: accessName(p.Anime), Resources: accessName(p.Resources), Manga: accessName(p.Manga),
		Music: accessName(p.Music),
		R18:   p.R18, CanUpload: p.CanUpload, UploadQuotaBytes: p.UploadQuotaBytes,
		CanOrganize: p.CanOrganize, CanTrash: p.CanTrash, SkipReview: p.SkipReview, CanShare: p.CanShare}
}

func (p Permissions) toAuth() auth.Permissions {
	return auth.Permissions{Anime: parseAccess(p.Anime), Resources: parseAccess(p.Resources), Manga: parseAccess(p.Manga),
		Music: parseAccess(p.Music),
		R18:   p.R18, CanUpload: p.CanUpload, UploadQuotaBytes: p.UploadQuotaBytes,
		CanOrganize: p.CanOrganize, CanTrash: p.CanTrash, SkipReview: p.SkipReview, CanShare: p.CanShare}
}

// Invite is a pending invite link.
type Invite struct {
	ID          int64       `json:"id"`
	Note        string      `json:"note"`
	Roles       []int64     `json:"roles" doc:"The roles the account made from it gets, besides the base role"`
	Permissions Permissions `json:"permissions" doc:"What those roles grant, as they stand now"`
	CreatedBy   string      `json:"createdBy"`
	CreatedAt   time.Time   `json:"createdAt"`
	ExpiresAt   time.Time   `json:"expiresAt"`
}

func toInvite(i *auth.Invite) Invite {
	return Invite{
		ID:          i.ID,
		Note:        i.Note,
		Roles:       ids(i.Roles),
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
