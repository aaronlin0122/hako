package api

import (
	"context"
	"net/http"
	"path"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/files"
	"github.com/aaronlin0122/hako/internal/resources"
)

// The library as cloud storage: its folders and files, changed from the
// web. The admin at home has all of it; a friend who may upload, their own
// folder, where their uploads go.

// FileEntry is a folder or file in the library.
type FileEntry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path" doc:"Relative to the library, '/'-separated"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size" doc:"Bytes; 0 for a folder"`
	Modified time.Time `json:"modified"`
	Tag      string    `json:"tag,omitempty" enum:"anime,manga,general,music" doc:"The category of the item the folder is"`
	ItemID   int64     `json:"itemId,omitempty"`
	Locked   bool      `json:"locked" doc:"It cannot be renamed, moved or put in the trash"`
	Holds    bool      `json:"holds" doc:"A folder with tagged folders somewhere in it"`
}

// FileItem is a tagged folder.
type FileItem struct {
	Tag  string `json:"tag" enum:"anime,manga,general,music"`
	ID   int64  `json:"id"`
	Path string `json:"path"`
}

// FileListing is one folder of the library.
type FileListing struct {
	Path    string      `json:"path" doc:"Empty for the library itself"`
	Entries []FileEntry `json:"entries"`
	Inside  *FileItem   `json:"inside,omitempty" doc:"The item the folder is or sits in"`
	Closed  bool        `json:"closed" doc:"Nothing can be made or moved into it"`
}

// TrashedFile is something in the library's trash.
type TrashedFile struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Original  string    `json:"original" doc:"Where it was"`
	Dir       bool      `json:"dir"`
	Size      int64     `json:"size"`
	DeletedAt time.Time `json:"deletedAt"`
	GoneAt    time.Time `json:"goneAt" doc:"When it is deleted for good"`
}

type filePathInput struct {
	Path string `query:"path" maxLength:"2000"`
}

type fileListingOutput struct{ Body FileListing }

type filePathOutput struct {
	Body struct {
		Path string `json:"path"`
	}
}

type makeFileFolderInput struct {
	Body struct {
		Parent string `json:"parent" maxLength:"2000"`
		Name   string `json:"name" minLength:"1" maxLength:"255"`
	}
}

type renameFileInput struct {
	Body struct {
		Path string `json:"path" minLength:"1" maxLength:"2000"`
		Name string `json:"name" minLength:"1" maxLength:"255"`
	}
}

type moveFilesInput struct {
	Body struct {
		Paths []string `json:"paths" minItems:"1" maxItems:"500"`
		To    string   `json:"to" maxLength:"2000"`
	}
}

type moveFilesOutput struct {
	Body struct {
		Paths []string `json:"paths" doc:"Where they are now"`
	}
}

type trashFilesInput struct {
	Body struct {
		Paths []string `json:"paths" minItems:"1" maxItems:"500"`
	}
}

type tagFolderInput struct {
	Body struct {
		Path string `json:"path" minLength:"1" maxLength:"2000"`
		Tag  string `json:"tag" enum:"general,music"`
	}
}

type tagFolderOutput struct {
	Body struct {
		ItemID int64 `json:"itemId"`
	}
}

type untagFolderInput struct {
	Body struct {
		Path string `json:"path" minLength:"1" maxLength:"2000"`
	}
}

type trashListOutput struct {
	Body struct {
		Items []TrashedFile `json:"items"`
	}
}

type trashedInput struct {
	ID int64 `path:"id"`
}

// fileOp is what someone does in their part of the library.
type fileOp int

const (
	fileRead fileOp = iota
	fileOrganize
	fileTrash
)

// fileScope is the part of the library the caller sees as theirs, if they
// may do op there.
type fileScope func(ctx context.Context, op fileOp) (files.Scope, error)

// adminFiles: the admin's is the whole library.
func adminFiles(context.Context, fileOp) (files.Scope, error) { return "", nil }

// ownFiles: a friend's is their own folder, while they may upload; what
// they may do in it, their roles say.
func (s *server) ownFiles(ctx context.Context, op fileOp) (files.Scope, error) {
	u := currentUser(ctx)
	switch {
	case u.IsAdmin() || !u.CanUpload:
		return "", files.ErrNoFolder
	case op == fileOrganize && !u.CanOrganize:
		return "", files.ErrCannotOrganize
	case op == fileTrash && !u.CanTrash:
		return "", files.ErrCannotTrash
	}
	sc := files.Scope(resources.FriendFolder(u))
	return sc, s.deps.Files.Make(ctx, sc)
}

func (s *server) registerFiles() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"files"}
	s.registerFileOps("/files", "", admin, adminFiles)
	s.registerFileOps("/me/files", "Own", huma.Middlewares{s.requireUser}, s.ownFiles)

	huma.Register(s.api, huma.Operation{
		OperationID: "listTrash",
		Method:      http.MethodGet,
		Path:        "/files/trash",
		Summary:     "What is in the trash, newest first",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*trashListOutput, error) {
		list, err := s.deps.Files.ListTrash(ctx)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &trashListOutput{}
		out.Body.Items = make([]TrashedFile, len(list))
		for i, t := range list {
			out.Body.Items[i] = TrashedFile{ID: t.ID, Name: t.Name, Original: t.Original, Dir: t.Dir, Size: t.Size,
				DeletedAt: t.DeletedAt, GoneAt: t.GoneAt}
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "restoreTrashed",
		Method:      http.MethodPost,
		Path:        "/files/trash/{id}/restore",
		Summary:     "Put something from the trash back where it was",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *trashedInput) (*filePathOutput, error) {
		p, err := s.deps.Files.Restore(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &filePathOutput{}
		out.Body.Path = p
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "purgeTrashed",
		Method:        http.MethodDelete,
		Path:          "/files/trash/{id}",
		Summary:       "Delete something in the trash for good",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Middlewares:   admin,
	}, func(ctx context.Context, in *trashedInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Files.Purge(ctx, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "tagFolder",
		Method:      http.MethodPost,
		Path:        "/files/tag",
		Summary:     "Make a folder an item of a category where it is",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *tagFolderInput) (*tagFolderOutput, error) {
		id, err := s.deps.Files.Tag(ctx, in.Body.Path, files.Tag(in.Body.Tag), currentUser(ctx))
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &tagFolderOutput{}
		out.Body.ItemID = id
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "untagFolder",
		Method:        http.MethodPost,
		Path:          "/files/untag",
		Summary:       "Make a folder plain again; its files stay",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Middlewares:   admin,
	}, func(ctx context.Context, in *untagFolderInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Files.Untag(ctx, in.Body.Path))
	})

}

// registerFileOps registers browsing and changing the folders of a part of
// the library under prefix: the whole of it for the admin, their own folder
// for a friend. Operation ids start with op ("" or "Own").
func (s *server) registerFileOps(prefix, op string, mw huma.Middlewares, scope fileScope) {
	tags := []string{"files"}
	id := func(verb, noun string) string { return verb + op + noun }

	huma.Register(s.api, huma.Operation{
		OperationID: id("list", "Files"),
		Method:      http.MethodGet,
		Path:        prefix,
		Summary:     "List a folder",
		Tags:        tags,
		Middlewares: mw,
	}, func(ctx context.Context, in *filePathInput) (*fileListingOutput, error) {
		sc, rel, err := scoped(ctx, scope, fileRead, in.Path)
		if err != nil {
			return nil, toHTTP(err)
		}
		l, err := s.deps.Files.List(ctx, rel)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &fileListingOutput{Body: FileListing{Path: sc.Out(l.Path), Entries: make([]FileEntry, len(l.Entries)), Closed: l.Closed}}
		for i, e := range l.Entries {
			out.Body.Entries[i] = FileEntry{Name: e.Name, Path: sc.Out(e.Path), Dir: e.Dir, Size: e.Size, Modified: e.Modified,
				Tag: string(e.Tag), ItemID: e.ItemID, Locked: e.Locked, Holds: e.Holds}
		}
		// The item a friend's folder sits in is never outside it: their
		// folder is no item.
		if it := l.Inside; it != nil {
			out.Body.Inside = &FileItem{Tag: string(it.Tag), ID: it.ID, Path: sc.Out(it.Path)}
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   id("make", "FileFolder"),
		Method:        http.MethodPost,
		Path:          prefix + "/folders",
		Summary:       "Make a folder",
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Middlewares:   mw,
	}, func(ctx context.Context, in *makeFileFolderInput) (*filePathOutput, error) {
		sc, parent, err := scoped(ctx, scope, fileOrganize, in.Body.Parent)
		if err != nil {
			return nil, toHTTP(err)
		}
		p, err := s.deps.Files.MakeFolder(ctx, parent, in.Body.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &filePathOutput{}
		out.Body.Path = sc.Out(p)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: id("rename", "File"),
		Method:      http.MethodPost,
		Path:        prefix + "/rename",
		Summary:     "Rename a folder or file",
		Tags:        tags,
		Middlewares: mw,
	}, func(ctx context.Context, in *renameFileInput) (*filePathOutput, error) {
		sc, rel, err := scoped(ctx, scope, fileOrganize, in.Body.Path)
		if err != nil {
			return nil, toHTTP(err)
		}
		p, err := s.deps.Files.Rename(ctx, rel, in.Body.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &filePathOutput{}
		out.Body.Path = sc.Out(p)
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: id("move", "Files"),
		Method:      http.MethodPost,
		Path:        prefix + "/move",
		Summary:     "Move folders and files into another folder; it stops at the first that cannot move",
		Tags:        tags,
		Middlewares: mw,
	}, func(ctx context.Context, in *moveFilesInput) (*moveFilesOutput, error) {
		sc, to, err := scoped(ctx, scope, fileOrganize, in.Body.To)
		if err != nil {
			return nil, toHTTP(err)
		}
		rels, err := inScope(sc, in.Body.Paths)
		if err != nil {
			return nil, toHTTP(err)
		}
		moved, err := s.deps.Files.Move(ctx, rels, to)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &moveFilesOutput{}
		out.Body.Paths = make([]string, len(moved))
		for i, p := range moved {
			out.Body.Paths[i] = sc.Out(p)
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   id("trash", "Files"),
		Method:        http.MethodPost,
		Path:          prefix + "/trash",
		Summary:       "Put folders and files in the trash for 30 days; a tagged folder stops being its item",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Middlewares:   mw,
	}, func(ctx context.Context, in *trashFilesInput) (*struct{}, error) {
		sc, _, err := scoped(ctx, scope, fileTrash, "")
		if err != nil {
			return nil, toHTTP(err)
		}
		rels, err := inScope(sc, in.Body.Paths)
		if err != nil {
			return nil, toHTTP(err)
		}
		return nil, toHTTP(s.deps.Files.Trash(ctx, rels, currentUser(ctx).ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: id("download", "LibraryFile"),
		Method:      http.MethodGet,
		Path:        prefix + "/download",
		Summary:     "Download a file, with Range support for resuming",
		Tags:        tags,
		Middlewares: mw,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *filePathInput) (*huma.StreamResponse, error) {
		_, rel, err := scoped(ctx, scope, fileRead, in.Path)
		if err != nil {
			return nil, toHTTP(err)
		}
		p, err := s.deps.Files.Open(ctx, rel)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveDownload(p, path.Base(rel), func() {}), nil
	})
}

// scoped is the caller's scope for op, and rel in it relative to the root.
func scoped(ctx context.Context, scope fileScope, op fileOp, rel string) (files.Scope, string, error) {
	sc, err := scope(ctx, op)
	if err != nil {
		return "", "", err
	}
	in, err := sc.In(rel)
	return sc, in, err
}

func inScope(sc files.Scope, rels []string) ([]string, error) {
	out := make([]string, len(rels))
	for i, rel := range rels {
		in, err := sc.In(rel)
		if err != nil {
			return nil, err
		}
		out[i] = in
	}
	return out, nil
}
