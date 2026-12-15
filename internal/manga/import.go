package manga

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/comic"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/hant"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
)

const (
	importJobKind = "manga.import"
	// modeSetting is the last way of placing files, shared with anime.
	modeSetting = "import_mode"
)

// Errors shown while preparing an import.
var (
	ErrSourceNotAbsolute = apperr.New(apperr.Invalid, "manga_source_not_absolute")
	ErrNoVolumes         = apperr.New(apperr.Invalid, "no_volumes")
	ErrTitleRequired     = apperr.New(apperr.Invalid, "manga_title_required")
	ErrRarParts          = apperr.New(apperr.Invalid, "manga_rar_parts")
	// ErrSeriesElsewhere: a folder becomes a series where it is, but the
	// series is in the library already, in another folder.
	ErrSeriesElsewhere = apperr.New(apperr.Conflict, "series_in_other_folder")
	// ErrFolderIsVolume: a folder of pictures alone is one volume, not a
	// series that can hold others.
	ErrFolderIsVolume = apperr.New(apperr.Invalid, "manga_folder_is_a_volume")
	// ErrVolumesFailed ends an import job in which some volumes were not
	// placed.
	ErrVolumesFailed = apperr.New(apperr.Internal, "volumes_not_imported")
)

// Why a volume in the preview is skipped.
const (
	reasonDuplicate   = "duplicate"    // another volume has the same number
	reasonAlreadyHave = "already_have" // the series has this volume
	reasonRarParts    = "rar_parts"    // one of a RAR split into parts
)

// rarPartName is a part of a RAR split in several: name.part1.rar, …
var rarPartName = regexp.MustCompile(`(?i)\.part\d+\.(rar|cbr)$`)

// rarParts says whether p is a part of a RAR split in several, either as
// name.partN.rar or the older name.rar with name.r00 after it. Such a
// volume lives in several files, which an import does not place together.
func rarParts(p string) bool {
	if rarPartName.MatchString(filepath.Base(p)) {
		return true
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".rar", ".cbr":
		base := strings.TrimSuffix(p, filepath.Ext(p))
		for _, next := range []string{".r00", ".R00"} {
			if _, err := os.Stat(base + next); err == nil {
				return true
			}
		}
	}
	return false
}

// PreviewVolume is one volume found at the source and what would happen
// to it.
type PreviewVolume struct {
	Source string
	// Name is the file's or folder's name.
	Name   string
	Format comic.Format
	Size   int64
	// Number is the recognised volume; 0 when none, which sorts it by name.
	Number float64
	Skip   bool
	Reason string
	// Target is the path in the library it would get.
	Target string
}

// Preview is what an import would do, for the admin to check and adjust.
type Preview struct {
	Title         string
	OriginalTitle string
	Authors       []string
	Date          string
	// TotalVolumes is how many volumes Bangumi lists, 0 if unknown.
	TotalVolumes int
	// MangaID is set when the series is already in the library.
	MangaID int64
	// R18 is the series' mark: its own once in the library, else Bangumi's.
	R18        bool
	Folder     string
	Volumes    []PreviewVolume
	TotalBytes int64
	// SameVolume is true when a link would be a hard link and a move a
	// rename.
	SameVolume bool
	// Linkable is false where the library's drive can hold no links
	// (FAT32, exFAT): then files are copied or moved.
	Linkable bool
	// InLibrary is true when the source is already inside the manga folder,
	// put there by hand: it can only be moved.
	InLibrary bool
	FreeBytes uint64
	LastMode  place.Mode
}

// found is a volume at an import's source.
type found struct {
	path   string
	format comic.Format
	size   int64
}

// scanSource finds the volumes at source: the file itself when it is one;
// in a folder, each volume file and each folder of pictures in it, or the
// folder itself when it holds pictures and nothing else that is a volume.
func scanSource(source string) ([]found, error) {
	fi, err := os.Stat(source)
	if err != nil {
		return nil, library.ErrSourceNotFound
	}
	if !fi.IsDir() {
		f, ok := comic.FormatOf(source)
		if !ok || f == comic.FormatFolder {
			return nil, ErrNoVolumes
		}
		return []found{{source, f, fi.Size()}}, nil
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return nil, library.ErrSourceNotFound
	}
	var out []found
	pictures := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(source, e.Name())
		switch {
		case e.IsDir():
			if size, n := pictureFolder(p); n > 0 {
				out = append(out, found{p, comic.FormatFolder, size})
			}
		case comic.IsVolumeFile(e.Name()):
			if info, err := e.Info(); err == nil {
				out = append(out, found{p, formatOf(p), info.Size()})
			}
		case comic.IsPicture(e.Name()):
			pictures = true
		}
	}
	if len(out) == 0 && pictures {
		if size, n := pictureFolder(source); n > 0 {
			out = append(out, found{source, comic.FormatFolder, size})
		}
	}
	if len(out) == 0 {
		return nil, ErrNoVolumes
	}
	slices.SortFunc(out, func(a, b found) int { return library.NaturalCompare(a.path, b.path) })
	return out, nil
}

// pictureFolder returns the size of the pictures under dir and how many.
func pictureFolder(dir string) (size int64, n int) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() && comic.IsPicture(d.Name()) {
			if fi, err := d.Info(); err == nil {
				size += fi.Size()
				n++
			}
		}
		return nil
	})
	return size, n
}

// metadata is what a series is called and about, from Bangumi or the admin.
type metadata struct {
	subjectID     int64
	title         string
	originalTitle string
	summary       string
	authors       []string
	date          string
	volumes       int
	r18           bool
	cover         string
}

func fromSubject(subj *bangumi.Subject) metadata {
	cover := subj.Images.Large
	if cover == "" {
		cover = subj.Images.Medium
	}
	return metadata{
		subjectID: subj.ID, title: subj.Title(), originalTitle: subj.Name, summary: hant.Convert(subj.Summary),
		authors: subj.Authors(), date: subj.Date, volumes: subj.Volumes, r18: subj.NSFW, cover: cover,
	}
}

// lookUp is the series' metadata: Bangumi's for subjectID, else only the
// title the admin gave. title, when not empty, replaces Bangumi's.
func (s *Service) lookUp(ctx context.Context, subjectID int64, title string) (metadata, error) {
	title = strings.TrimSpace(title)
	if subjectID == 0 {
		if title == "" {
			return metadata{}, ErrTitleRequired
		}
		return metadata{title: title}, nil
	}
	subj, err := s.bgm.Subject(ctx, subjectID)
	if err != nil {
		return metadata{}, err
	}
	md := fromSubject(subj)
	if title != "" {
		md.title = title
	}
	return md, nil
}

// Preview scans source (a folder or one volume) for volumes of a series:
// the Bangumi subject subjectID, or one the admin names with title alone.
func (s *Service) Preview(ctx context.Context, source string, subjectID int64, title string) (*Preview, error) {
	return s.preview(ctx, filepath.Clean(strings.TrimSpace(source)), "", subjectID, title)
}

// PreviewHere is Preview for the folder here in the library (relative to
// the root, '/'-separated) becoming the series where it is: its volumes
// keep their names and places.
func (s *Service) PreviewHere(ctx context.Context, here string, subjectID int64, title string) (*Preview, error) {
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	return s.preview(ctx, abs(root, here), here, subjectID, title)
}

func (s *Service) preview(ctx context.Context, source, here string, subjectID int64, title string) (*Preview, error) {
	root, err := s.root(ctx)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(source) {
		return nil, ErrSourceNotAbsolute
	}
	vols, err := scanSource(source)
	if err != nil {
		return nil, err
	}
	inLibrary := here != ""
	if inLibrary {
		if vols[0].path == source {
			return nil, ErrFolderIsVolume
		}
	} else if inLibrary, err = s.checkSource(ctx, source); err != nil {
		return nil, err
	}
	md, err := s.lookUp(ctx, subjectID, title)
	if err != nil {
		return nil, err
	}
	p := &Preview{
		Title: md.title, OriginalTitle: md.originalTitle, Authors: md.authors, Date: md.date,
		TotalVolumes: md.volumes, LastMode: s.lastMode(ctx), Folder: library.MangaDir + "/" + FolderName(md.title, md.date), R18: md.r18,
	}
	if here != "" {
		p.Folder = here
	}
	have := map[float64]bool{}
	var taken []string
	if existing, err := s.existing(ctx, subjectID, md.title); err != nil {
		return nil, err
	} else if existing != nil {
		if here != "" && !strings.EqualFold(existing.folder, here) {
			return nil, ErrSeriesElsewhere
		}
		p.MangaID, p.Folder, p.R18 = existing.id, existing.folder, existing.r18
		if have, taken, err = s.volumesOf(ctx, existing.id); err != nil {
			return nil, err
		}
	}
	seen := map[float64]bool{}
	for _, v := range vols {
		name := filepath.Base(v.path)
		pv := PreviewVolume{Source: v.path, Name: name, Format: v.format, Size: v.size,
			Target: p.Folder + "/" + place.SafeName(name)}
		if here != "" {
			pv.Target = relTo(root, v.path)
		}
		if n, ok := ParseVolume(name); ok {
			pv.Number = n
		}
		switch {
		case rarParts(v.path):
			pv.Skip, pv.Reason = true, reasonRarParts
		case pv.Number > 0 && have[pv.Number], slices.ContainsFunc(taken, func(t string) bool { return strings.EqualFold(t, pv.Target) }):
			pv.Skip, pv.Reason = true, reasonAlreadyHave
		case pv.Number > 0 && seen[pv.Number]:
			pv.Skip, pv.Reason = true, reasonDuplicate
		}
		if !pv.Skip {
			seen[pv.Number] = pv.Number > 0
			p.TotalBytes += pv.Size
		}
		p.Volumes = append(p.Volumes, pv)
	}
	srcDir := source
	if fi, err := os.Stat(source); err == nil && !fi.IsDir() {
		srcDir = filepath.Dir(source)
	}
	p.SameVolume, _ = disk.SameVolume(srcDir, root)
	p.Linkable = disk.Linkable(srcDir, root)
	if !p.Linkable && p.LastMode == place.ModeLink {
		p.LastMode = place.ModeCopy
	}
	p.InLibrary = inLibrary
	p.FreeBytes, _ = disk.Free(root)
	return p, nil
}

// existing is the series an import adds to: the one from the same Bangumi
// subject, or for one entered by hand, the one with the same title.
func (s *Service) existing(ctx context.Context, subjectID int64, title string) (*seriesRow, error) {
	if subjectID != 0 {
		return s.seriesByBangumi(ctx, subjectID)
	}
	var r seriesRow
	err := s.db.QueryRowContext(ctx, `SELECT id, title, folder, r18 FROM manga WHERE bangumi_id IS NULL AND title = ?`, title).
		Scan(&r.id, &r.title, &r.folder, &r.r18)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

// volumesOf returns the numbers of a series' volumes and their paths.
func (s *Service) volumesOf(ctx context.Context, id int64) (map[float64]bool, []string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT coalesce(number, 0), path FROM manga_volumes WHERE manga_id = ?`, id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	have := map[float64]bool{}
	var paths []string
	for rows.Next() {
		var n float64
		var p string
		if err := rows.Scan(&n, &p); err != nil {
			return nil, nil, err
		}
		if n > 0 {
			have[n] = true
		}
		paths = append(paths, p)
	}
	return have, paths, rows.Err()
}

func (s *Service) lastMode(ctx context.Context) place.Mode {
	var v string
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, modeSetting).Scan(&v)
	if m := place.Mode(v); m.Valid() {
		return m
	}
	return place.ModeLink
}

// checkSource reports whether source is already inside the library, which
// only the manga folder may be, outside the series hako keeps there, and a
// friend's manga upload.
func (s *Service) checkSource(ctx context.Context, source string) (bool, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return false, err
	}
	if !st.Configured || !library.Within(st.Root, source) {
		return false, nil
	}
	if id, err := s.uploadAt(ctx, source); err != nil || id != 0 {
		return true, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT folder FROM manga`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var taken []string
	for rows.Next() {
		var folder string
		if err := rows.Scan(&folder); err != nil {
			return false, err
		}
		taken = append(taken, folder)
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return st.CheckSource(source, []string{st.Dir(library.MangaDir)}, taken)
}

// ImportItem is one volume the admin chose to add, with its number (0 for
// none).
type ImportItem struct {
	Source string  `json:"source"`
	Number float64 `json:"number"`
}

// ImportRequest adds the volumes at Source to a series: the Bangumi
// subject SubjectID, or with SubjectID 0, one called Title.
type ImportRequest struct {
	SubjectID int64
	Title     string
	Source    string
	Mode      place.Mode
	Items     []ImportItem
	// R18 marks a new series R18, as Bangumi may already have; one in the
	// library keeps its own mark.
	R18 bool
	// Here, instead of Source and Mode, is the folder in the library
	// (relative to the root, '/'-separated) that becomes the series where
	// it is, its volumes recorded as they are.
	Here string
}

type importPayload struct {
	MangaID int64        `json:"mangaId"`
	Mode    place.Mode   `json:"mode"`
	Source  string       `json:"source"`
	Items   []ImportItem `json:"items"`
	// Here: the items stay where they are, in the series' folder.
	Here bool `json:"here,omitempty"`
}

// StartImport saves the series now, so it appears at once, and queues the
// file work, which queues the making of each volume's pages.
func (s *Service) StartImport(ctx context.Context, req ImportRequest) (mangaID, jobID int64, err error) {
	if req.Here != "" {
		req.Mode = place.ModeMove // nothing is placed: the volumes are the library's own
	}
	if !req.Mode.Valid() {
		return 0, 0, library.ErrInvalidMode
	}
	if len(req.Items) == 0 {
		return 0, 0, library.ErrNothingToImport
	}
	root, err := s.root(ctx)
	if err != nil {
		return 0, 0, err
	}
	source := filepath.Clean(strings.TrimSpace(req.Source))
	if req.Here != "" {
		source = abs(root, req.Here)
	}
	if !filepath.IsAbs(source) {
		return 0, 0, ErrSourceNotAbsolute
	}
	if req.Here == "" {
		if inLibrary, err := s.checkSource(ctx, source); err != nil {
			return 0, 0, err
		} else if inLibrary && req.Mode != place.ModeMove {
			return 0, 0, library.ErrMoveOnly
		}
	}
	for _, it := range req.Items {
		if it.Number < 0 || !library.Within(source, it.Source) || (req.Here != "" && filepath.Clean(it.Source) == source) {
			return 0, 0, library.ErrOutsideSource
		}
		if _, ok := comic.FormatOf(it.Source); !ok {
			return 0, 0, ErrNoVolumes
		}
		if rarParts(it.Source) {
			return 0, 0, ErrRarParts
		}
		if err := library.CheckWriting(ctx, it.Source); err != nil {
			return 0, 0, err
		}
	}
	md, err := s.lookUp(ctx, req.SubjectID, req.Title)
	if err != nil {
		return 0, 0, err
	}
	md.r18 = md.r18 || req.R18
	if mangaID, err = s.saveSeries(ctx, md, source, req.Here); err != nil {
		return 0, 0, err
	}
	if md.cover != "" {
		s.saveCover(ctx, mangaID, md.cover)
	}
	if req.Here == "" {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, modeSetting, string(req.Mode)); err != nil {
			return 0, 0, err
		}
	}
	jobID, err = s.jobs.Enqueue(ctx, importJobKind, md.title,
		importPayload{MangaID: mangaID, Mode: req.Mode, Source: source, Items: req.Items, Here: req.Here != ""})
	return mangaID, jobID, err
}

// saveSeries adds the series, or for one already in the library, keeps it
// and its title. source is where its volumes come from; here, when set,
// is the folder that becomes the series where it is.
func (s *Service) saveSeries(ctx context.Context, md metadata, source, here string) (int64, error) {
	existing, err := s.existing(ctx, md.subjectID, md.title)
	if err != nil || existing != nil {
		if existing != nil {
			if here != "" && !strings.EqualFold(existing.folder, here) {
				return 0, ErrSeriesElsewhere
			}
			return existing.id, nil
		}
		return 0, err
	}
	folder := library.MangaDir + "/" + FolderName(md.title, md.date)
	if here != "" {
		folder = here
	}
	root, rootErr := s.root(ctx)
	// Two series of one name and year get folders of their own. Windows
	// matches names regardless of case, and a removed series may have left
	// its folder: either way the volumes would mix, and removing one series
	// with its files would take the other's.
	for n := 2; ; n++ {
		var taken bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM manga WHERE fold(folder) = fold(?))`, folder).Scan(&taken); err != nil {
			return 0, err
		}
		if taken && here != "" {
			return 0, ErrSeriesElsewhere
		}
		if !taken && rootErr == nil && here == "" {
			dir := filepath.Join(root, folder)
			_, err := os.Lstat(dir)
			taken = err == nil && !library.Within(dir, source)
		}
		if !taken {
			break
		}
		folder = fmt.Sprintf("%s/%s %d", library.MangaDir, FolderName(md.title, md.date), n)
	}
	subject := sql.NullInt64{Int64: md.subjectID, Valid: md.subjectID != 0}
	now := time.Now().Unix()
	var id int64
	err = s.db.QueryRowContext(ctx, `INSERT INTO manga (bangumi_id, title, original_title, summary, authors, date,
		total_volumes, folder, r18, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		subject, md.title, md.originalTitle, md.summary, strings.Join(md.authors, "、"), md.date, md.volumes, folder,
		md.r18, now, now).Scan(&id)
	return id, err
}

// runImport places each volume and records it, then queues the making of
// its pages. A volume that fails does not stop the others; the job fails at
// the end naming them.
func (s *Service) runImport(ctx context.Context, job *jobs.Job, progress jobs.Progress) error {
	var p importPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	root, err := s.root(ctx)
	if err != nil {
		return err
	}
	series, err := s.seriesByID(ctx, p.MangaID)
	if err != nil {
		return err
	}
	importOne := s.importOne
	if p.Here {
		importOne = s.recordHere
	} else if err := os.MkdirAll(abs(root, series.folder), 0o755); err != nil {
		return err
	}
	progress(0, len(p.Items))
	var failed []string
	for i, it := range p.Items {
		if err := ctx.Err(); err != nil {
			return err
		}
		id, err := importOne(ctx, root, series, p.Mode, it)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("volume not imported", "manga", series.id, "source", it.Source, "err", err)
			failed = append(failed, filepath.Base(it.Source))
		} else if err := s.queueView(ctx, id); err != nil {
			slog.Warn("volume pages not queued", "volume", id, "err", err)
		}
		progress(i+1, len(p.Items))
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE manga SET updated_at = ? WHERE id = ?`, time.Now().Unix(), series.id); err != nil {
		return err
	}
	if len(failed) > 0 {
		return ErrVolumesFailed.With("count", len(failed), "volumes", apperr.Names(failed))
	}
	if p.Here {
		// A friend's upload made a series where it is is done with too.
		upload, err := s.uploadAt(ctx, p.Source)
		switch {
		case err != nil:
			slog.Warn("manga upload not looked up", "source", p.Source, "err", err)
		case upload != 0:
			if err := s.uploads.SettleMangaUpload(ctx, upload); err != nil {
				slog.Warn("manga upload not settled", "upload", upload, "err", err)
			}
		}
	}
	if p.Mode == place.ModeMove && !p.Here {
		// A friend's upload is done with; what was dropped into 漫畫 is now sorted.
		upload, err := s.uploadAt(ctx, p.Source)
		switch {
		case err != nil:
			slog.Warn("manga upload not looked up", "source", p.Source, "err", err)
		case upload != 0:
			if err := s.uploads.FinishMangaUpload(ctx, upload); err != nil {
				slog.Warn("manga upload not finished", "upload", upload, "err", err)
			}
		case library.Within(filepath.Join(root, library.MangaDir), p.Source):
			place.RemoveEmptyDirs(p.Source)
		}
	}
	return nil
}

// uploadAt returns the friend's manga upload that source is, or is in; 0
// for none.
func (s *Service) uploadAt(ctx context.Context, source string) (int64, error) {
	if s.uploads == nil {
		return 0, nil
	}
	uploads, err := s.uploads.MangaUploads(ctx)
	if err != nil {
		return 0, err
	}
	for id, dir := range uploads {
		if library.Within(dir, source) {
			return id, nil
		}
	}
	return 0, nil
}

// importOne places one volume, a file or a folder of pictures, and records
// it.
func (s *Service) importOne(ctx context.Context, root string, series *seriesRow, mode place.Mode, it ImportItem) (int64, error) {
	rel := series.folder + "/" + place.SafeName(filepath.Base(it.Source))
	dst := abs(root, rel)
	// A move done on an earlier run has no source left, recorded or cut
	// short before it was: what is in place is recorded (again).
	_, srcErr := os.Stat(it.Source)
	_, dstErr := os.Stat(dst)
	moved := errors.Is(srcErr, fs.ErrNotExist)
	if moved {
		var id int64
		if err := s.db.QueryRowContext(ctx, `SELECT id FROM manga_volumes WHERE path = ?`, rel).Scan(&id); err == nil {
			return id, nil
		}
		if mode != place.ModeMove || dstErr != nil {
			return 0, errors.New("the source is gone")
		}
	}
	at := it.Source
	if moved {
		at = dst
	}
	format, ok := comic.FormatOf(at)
	if !ok {
		return 0, errors.New("not a volume")
	}
	storage := place.StorageMove
	if !moved {
		// A folder of that name recorded from another source is another
		// volume (two folders both named 第1卷, from different places):
		// the two are not merged into one.
		var other string
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(source_path, '') FROM manga_volumes WHERE path = ?`, rel).Scan(&other)
		if err == nil && format == comic.FormatFolder && !strings.EqualFold(filepath.Clean(other), filepath.Clean(it.Source)) {
			return 0, fmt.Errorf("%s: %w", filepath.Base(dst), place.ErrTaken)
		}
		if format == comic.FormatFolder {
			storage, err = placeFolder(ctx, it.Source, dst, mode)
		} else {
			storage, err = place.Place(ctx, it.Source, dst, mode, nil)
		}
		if err != nil {
			return 0, err
		}
	}
	size := int64(0)
	if format == comic.FormatFolder {
		size, _ = pictureFolder(dst)
	} else if fi, err := os.Stat(dst); err == nil {
		size = fi.Size()
	}
	num := sql.NullFloat64{Float64: it.Number, Valid: it.Number > 0}
	name := strings.TrimSuffix(filepath.Base(it.Source), filepath.Ext(it.Source))
	if format == comic.FormatFolder {
		name = filepath.Base(it.Source)
	}
	var id int64
	err := s.db.QueryRowContext(ctx, `INSERT INTO manga_volumes
		(manga_id, number, name, path, format, size_bytes, storage, source_path, added_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (path) DO UPDATE SET number = excluded.number, size_bytes = excluded.size_bytes,
			storage = excluded.storage, source_path = excluded.source_path, view = 'pending', view_error = ''
		RETURNING id`,
		series.id, num, name, rel, string(format), size, string(storage), it.Source, time.Now().Unix()).Scan(&id)
	return id, err
}

// recordHere records a volume of a series made where its folder is: the
// file or folder of pictures as it is, nothing placed.
func (s *Service) recordHere(ctx context.Context, root string, series *seriesRow, _ place.Mode, it ImportItem) (int64, error) {
	folder := abs(root, series.folder)
	if !library.Within(folder, it.Source) || filepath.Clean(it.Source) == folder {
		return 0, library.ErrOutsideSource
	}
	format, ok := comic.FormatOf(it.Source)
	if !ok {
		return 0, errors.New("not a volume")
	}
	var size int64
	if format == comic.FormatFolder {
		size, _ = pictureFolder(it.Source)
	} else if fi, err := os.Stat(it.Source); err == nil {
		size = fi.Size()
	} else {
		return 0, errors.New("the file is gone")
	}
	num := sql.NullFloat64{Float64: it.Number, Valid: it.Number > 0}
	name := strings.TrimSuffix(filepath.Base(it.Source), filepath.Ext(it.Source))
	if format == comic.FormatFolder {
		name = filepath.Base(it.Source)
	}
	var id int64
	err := s.db.QueryRowContext(ctx, `INSERT INTO manga_volumes
		(manga_id, number, name, path, format, size_bytes, storage, source_path, added_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', ?)
		ON CONFLICT (path) DO UPDATE SET number = excluded.number, size_bytes = excluded.size_bytes,
			view = 'pending', view_error = ''
		RETURNING id`,
		series.id, num, name, relTo(root, it.Source), string(format), size, string(place.StorageMove), time.Now().Unix()).Scan(&id)
	return id, err
}

// relTo is p, a path in the library at root, relative to it and
// '/'-separated.
func relTo(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}

// placeFolder places every file in a folder of pictures, keeping its
// layout, and empties the source of a move. The folder's storage is its
// files', or mixed.
func placeFolder(ctx context.Context, src, dst string, mode place.Mode) (place.Storage, error) {
	var storage place.Storage
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		st, err := place.Place(ctx, p, to, mode, nil)
		if err != nil {
			return err
		}
		if storage != "" && storage != st {
			st = storageMixed
		}
		storage = st
		return nil
	})
	if err != nil {
		return "", err
	}
	if storage == "" {
		return "", ErrNoVolumes
	}
	if mode == place.ModeMove {
		place.RemoveEmptyDirs(src)
	}
	return storage, nil
}

// storageMixed is a folder whose files were placed in different ways.
const storageMixed place.Storage = "mixed"

// formatOf is the form of a file scanSource found to be a volume.
func formatOf(p string) comic.Format {
	f, _ := comic.FormatOf(p)
	return f
}
