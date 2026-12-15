package api

import (
	"context"
	"net/http"
	"path"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/files"
)

// The library as cloud storage: its folders and files, changed from the
// web. Only the admin at home, until roles give friends their share.

// FileEntry is a folder or file in the library.
type FileEntry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path" doc:"Relative to the library, '/'-separated"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size" doc:"Bytes; 0 for a folder"`
	Modified time.Time `json:"modified"`
	Tag      string    `json:"tag,omitempty" enum:"anime,manga,general" doc:"The category of the item the folder is"`
	ItemID   int64     `json:"itemId,omitempty"`
	Locked   bool      `json:"locked" doc:"It cannot be renamed, moved or put in the trash"`
	Holds    bool      `json:"holds" doc:"A folder with tagged folders somewhere in it"`
}

// FileItem is a tagged folder.
type FileItem struct {
	Tag  string `json:"tag" enum:"anime,manga,general"`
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
		Tag  string `json:"tag" enum:"general"`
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

func (s *server) registerFiles() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"files"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listFiles",
		Method:      http.MethodGet,
		Path:        "/files",
		Summary:     "List a folder of the library",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *filePathInput) (*fileListingOutput, error) {
		l, err := s.deps.Files.List(ctx, in.Path)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &fileListingOutput{Body: FileListing{Path: l.Path, Entries: make([]FileEntry, len(l.Entries)), Closed: l.Closed}}
		for i, e := range l.Entries {
			out.Body.Entries[i] = FileEntry{Name: e.Name, Path: e.Path, Dir: e.Dir, Size: e.Size, Modified: e.Modified,
				Tag: string(e.Tag), ItemID: e.ItemID, Locked: e.Locked, Holds: e.Holds}
		}
		if it := l.Inside; it != nil {
			out.Body.Inside = &FileItem{Tag: string(it.Tag), ID: it.ID, Path: it.Path}
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "makeFileFolder",
		Method:        http.MethodPost,
		Path:          "/files/folders",
		Summary:       "Make a folder in the library",
		Tags:          tags,
		DefaultStatus: http.StatusCreated,
		Middlewares:   admin,
	}, func(ctx context.Context, in *makeFileFolderInput) (*filePathOutput, error) {
		p, err := s.deps.Files.MakeFolder(ctx, in.Body.Parent, in.Body.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &filePathOutput{}
		out.Body.Path = p
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "renameFile",
		Method:      http.MethodPost,
		Path:        "/files/rename",
		Summary:     "Rename a folder or file of the library",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *renameFileInput) (*filePathOutput, error) {
		p, err := s.deps.Files.Rename(ctx, in.Body.Path, in.Body.Name)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &filePathOutput{}
		out.Body.Path = p
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "moveFiles",
		Method:      http.MethodPost,
		Path:        "/files/move",
		Summary:     "Move folders and files into another folder of the library; it stops at the first that cannot move",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *moveFilesInput) (*moveFilesOutput, error) {
		moved, err := s.deps.Files.Move(ctx, in.Body.Paths, in.Body.To)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &moveFilesOutput{}
		out.Body.Paths = moved
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "trashFiles",
		Method:        http.MethodPost,
		Path:          "/files/trash",
		Summary:       "Put folders and files in the trash for 30 days; a tagged folder stops being its item",
		Tags:          tags,
		DefaultStatus: http.StatusNoContent,
		Middlewares:   admin,
	}, func(ctx context.Context, in *trashFilesInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Files.Trash(ctx, in.Body.Paths, currentUser(ctx).ID))
	})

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

	huma.Register(s.api, huma.Operation{
		OperationID: "downloadLibraryFile",
		Method:      http.MethodGet,
		Path:        "/files/download",
		Summary:     "Download a file of the library, with Range support for resuming",
		Tags:        tags,
		Middlewares: admin,
		Responses:   binaryResponse("application/octet-stream"),
	}, func(ctx context.Context, in *filePathInput) (*huma.StreamResponse, error) {
		p, err := s.deps.Files.Open(ctx, in.Path)
		if err != nil {
			return nil, toHTTP(err)
		}
		return serveDownload(p, path.Base(in.Path), func() {}), nil
	})
}
