package anime

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/disk"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
	"github.com/aaronlin0122/hako/internal/tmdb"
)

const (
	importJobKind = "anime.import"
	modeSetting   = "import_mode"
	seasonFolder  = "Season 01"
)

// Errors shown while preparing an import.
var (
	ErrSourceNotAbsolute = apperr.New(apperr.Invalid, "anime_source_not_absolute")
	// ErrWorkElsewhere: a folder becomes a work where it is, but the work
	// is in the library already, in another folder.
	ErrWorkElsewhere    = apperr.New(apperr.Conflict, "work_in_other_folder")
	ErrNoVideos         = apperr.New(apperr.Invalid, "no_videos")
	ErrBadEpisodeNumber = apperr.New(apperr.Invalid, "bad_episode_number")
	// ErrEpisodesFailed ends an import job in which some files were not placed.
	ErrEpisodesFailed = apperr.New(apperr.Internal, "episodes_not_imported")
)

// Why a file in the preview is skipped.
const (
	reasonExtra       = "extra"          // an opening, ending or bonus
	reasonUnknown     = "unknown_number" // no episode number recognised
	reasonDuplicate   = "duplicate"      // another file has the same number
	reasonAlreadyHave = "already_have"   // the episode already has a file
)

// PreviewFile is one video found at the source and what would happen to it.
type PreviewFile struct {
	Source string
	Size   int64
	// Number is the recognised episode; 0 when none.
	Number float64
	Skip   bool
	Reason string
	// Subtitles are the subtitle files that go with it, Traditional
	// Chinese first.
	Subtitles []string
	// Target is the path in the library it would get.
	Target string
}

// Preview is what an import would do, for the admin to check and adjust.
type Preview struct {
	Title         string
	OriginalTitle string
	AirDate       string
	Episodes      int
	// Metadata says where the title and summary come from: FromTMDB,
	// FromBangumi or FromBangumiNoKey.
	Metadata string
	// WorkID is set when the work is already in the library.
	WorkID     int64
	Folder     string
	Files      []PreviewFile
	TotalBytes int64
	// SameVolume is true when a link would be a hard link and a move a
	// rename; false means a symbolic link, or copy then delete.
	SameVolume bool
	// Linkable is false where the library's drive can hold no links
	// (FAT32, exFAT): then files are copied or moved.
	Linkable bool
	// InLibrary is true when the source is already inside the library,
	// dropped into the anime folder by hand: it can only be moved.
	InLibrary bool
	FreeBytes uint64
	LastMode  place.Mode
}

// Preview scans source (a folder or one video) for episodes of a Bangumi
// subject. title, if not empty, replaces the title found on TMDB or Bangumi.
func (s *Service) Preview(ctx context.Context, source string, subjectID int64, title string) (*Preview, error) {
	return s.preview(ctx, source, "", subjectID, title)
}

// PreviewHere is Preview for the folder here in the library (relative to
// the root, '/'-separated) becoming the work where it is: its files keep
// their names and places.
func (s *Service) PreviewHere(ctx context.Context, here string, subjectID int64, title string) (*Preview, error) {
	root, err := s.libRoot(ctx)
	if err != nil {
		return nil, err
	}
	return s.preview(ctx, filepath.Join(root, filepath.FromSlash(here)), here, subjectID, title)
}

func (s *Service) preview(ctx context.Context, source, here string, subjectID int64, title string) (*Preview, error) {
	root, err := s.libRoot(ctx)
	if err != nil {
		return nil, err
	}
	videos, subs, err := scanSource(source)
	if err != nil {
		return nil, err
	}
	inLibrary := here != ""
	if !inLibrary {
		if inLibrary, err = s.checkSource(ctx, source); err != nil {
			return nil, err
		}
	}
	subj, err := s.bgm.Subject(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	eps, err := s.bgm.Episodes(ctx, subjectID)
	if err != nil {
		return nil, err
	}

	w, err := s.workByBangumi(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	if here != "" && w != nil && !strings.EqualFold(w.folder, here) {
		return nil, ErrWorkElsewhere
	}
	var known *tmdb.Match
	if w != nil {
		known = w.match
	}
	md := s.metadata(ctx, subj, eps, known)
	p := &Preview{
		Title:         strings.TrimSpace(title),
		OriginalTitle: subj.Name,
		AirDate:       subj.Date,
		Episodes:      subj.Episodes(),
		Metadata:      md.from,
		LastMode:      s.lastMode(ctx),
	}
	if p.Title == "" {
		p.Title = md.title
		if w != nil {
			p.Title = w.title // more episodes keep the name it has
		}
	}
	p.Folder = library.AnimeDir + "/" + FolderName(p.Title, subj.Date)
	if here != "" {
		p.Folder = here
	}
	have := map[float64]bool{}
	if w != nil {
		p.WorkID, p.Folder = w.id, w.folder
		if have, err = s.episodesWithFiles(ctx, w.id); err != nil {
			return nil, err
		}
	}

	bySort := map[float64]float64{}
	isEp := map[float64]bool{}
	for _, e := range eps {
		isEp[e.Ep] = true
		bySort[e.Sort] = e.Ep
	}
	ova := subj.Platform == "OVA"
	type parsed struct {
		n         float64
		ok, extra bool
	}
	names := make([]parsed, len(videos))
	// Of several files for one episode the newest revision is taken
	// ("- 05v2" over "- 05"); among equals, the first.
	best := map[float64]int{}
	for i, v := range videos {
		n, ok, extra := ParseEpisode(v.path, ova)
		if ok && !isEp[n] {
			// A later cour numbered on from the first: Bangumi's sort is
			// the running number and ep restarts at 1.
			if ep, found := bySort[n]; found {
				n = ep
			}
		}
		names[i] = parsed{n, ok, extra}
		if b, found := best[n]; ok && !extra && (!found || Version(v.path) > Version(videos[b].path)) {
			best[n] = i
		}
	}
	for i, v := range videos {
		f := PreviewFile{Source: v.path, Size: v.size}
		n, ok, extra := names[i].n, names[i].ok, names[i].extra
		switch {
		case extra:
			f.Skip, f.Reason = true, reasonExtra
		case !ok:
			f.Skip, f.Reason = true, reasonUnknown
		case best[n] != i:
			f.Number, f.Skip, f.Reason = n, true, reasonDuplicate
		case have[n]:
			f.Number, f.Skip, f.Reason = n, true, reasonAlreadyHave
		default:
			f.Number = n
		}
		f.Subtitles = matchSubtitles(v.path, f.Number, subs, ova)
		switch {
		case here != "":
			f.Target = relTo(root, v.path)
		case f.Number > 0:
			f.Target = targetPath(p.Folder, p.Title, f.Number, v.path)
		}
		if !f.Skip {
			p.TotalBytes += f.Size
		}
		p.Files = append(p.Files, f)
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

func (s *Service) episodesWithFiles(ctx context.Context, workID int64) (map[float64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT number FROM episodes WHERE work_id = ? AND path IS NOT NULL`, workID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[float64]bool{}
	for rows.Next() {
		var n float64
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		have[n] = true
	}
	return have, rows.Err()
}

func (s *Service) lastMode(ctx context.Context) place.Mode {
	var v string
	_ = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, modeSetting).Scan(&v)
	if m := place.Mode(v); m.Valid() {
		return m
	}
	return place.ModeLink
}

type foundFile struct {
	path string
	size int64
}

// scanSource lists videos and subtitles at source, a folder (searched with
// its sub-folders) or a single video.
func scanSource(source string) (videos []foundFile, subs []string, err error) {
	source = strings.TrimSpace(source)
	if !filepath.IsAbs(source) {
		return nil, nil, ErrSourceNotAbsolute
	}
	fi, err := os.Stat(source)
	if err != nil {
		return nil, nil, library.ErrSourceNotFound
	}
	if !fi.IsDir() {
		if !IsVideo(source) {
			return nil, nil, ErrNoVideos
		}
		entries, _ := os.ReadDir(filepath.Dir(source))
		for _, e := range entries {
			if !e.IsDir() && IsSubtitle(e.Name()) {
				subs = append(subs, filepath.Join(filepath.Dir(source), e.Name()))
			}
		}
		return []foundFile{{source, fi.Size()}}, subs, nil
	}
	err = filepath.WalkDir(source, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable folders are skipped, not fatal
		}
		if strings.HasPrefix(d.Name(), ".") && path != source {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		switch {
		case IsVideo(path):
			info, err := d.Info()
			if err == nil {
				videos = append(videos, foundFile{path, info.Size()})
			}
		case IsSubtitle(path):
			subs = append(subs, path)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if len(videos) == 0 {
		return nil, nil, ErrNoVideos
	}
	slices.SortFunc(videos, func(a, b foundFile) int { return library.NaturalCompare(a.path, b.path) })
	return videos, subs, nil
}

// matchSubtitles finds the subtitles for a video: those whose name starts
// with the video's name ("ep01.mkv" → "ep01.sc.ass", "ep01.tc.ass"), or
// failing that those in its folder whose name gives the same episode number.
func matchSubtitles(video string, number float64, subs []string, ova bool) []string {
	base := strings.TrimSuffix(video, filepath.Ext(video))
	var byName []string
	for _, s := range subs {
		// "ep12.5.sc.ass" belongs to episode 12.5, not 12. Names match
		// in any case, as Windows matches them.
		n := len(base) + 1
		if len(s) > n && strings.EqualFold(s[:n], base+".") && (s[n] < '0' || s[n] > '9') {
			byName = append(byName, s)
		}
	}
	if len(byName) > 0 {
		return traditionalFirst(byName)
	}
	if number <= 0 {
		return nil
	}
	var byNumber []string
	for _, s := range subs {
		if n, ok, _ := ParseEpisode(s, ova); ok && n == number && filepath.Dir(s) == filepath.Dir(video) {
			byNumber = append(byNumber, s)
		}
	}
	return traditionalFirst(byNumber)
}

// traditionalFirst sorts subtitles by name with the Traditional Chinese
// ones ("tc", "cht", "繁") first, so the player picks one of those.
func traditionalFirst(subs []string) []string {
	traditional := func(s string) bool {
		l := strings.ToLower(filepath.Base(s))
		for _, tag := range []string{".tc.", ".cht.", "繁", ".zh-hant.", ".big5."} {
			if strings.Contains(l, tag) {
				return true
			}
		}
		return false
	}
	slices.SortFunc(subs, func(a, b string) int {
		if ta, tb := traditional(a), traditional(b); ta != tb {
			if ta {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	return subs
}

// targetPath is the episode's path in the library, with / separators.
func targetPath(folder, title string, number float64, video string) string {
	return folder + "/" + seasonFolder + "/" + EpisodeBase(title, number) + strings.ToLower(filepath.Ext(video))
}

// subtitleTarget names a subtitle after its video's target, keeping any
// language tag: "x.sc.ass" next to "x.mkv" becomes "<target>.sc.ass".
func subtitleTarget(videoTarget, video, sub string) string {
	tail := filepath.Ext(sub)
	videoBase := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	if name := filepath.Base(sub); strings.HasPrefix(name, videoBase+".") {
		tail = name[len(videoBase):]
	}
	return strings.TrimSuffix(videoTarget, filepath.Ext(videoTarget)) + strings.ToLower(tail)
}

// ImportItem is one file the admin chose to add, as which episode.
type ImportItem struct {
	Source    string   `json:"source"`
	Number    float64  `json:"number"`
	Subtitles []string `json:"subtitles,omitempty"`
}

// ImportRequest adds files at Source to the work for SubjectID.
type ImportRequest struct {
	SubjectID int64
	Title     string
	Source    string
	Mode      place.Mode
	Items     []ImportItem
	// Here, instead of Source and Mode, is the folder in the library
	// (relative to the root, '/'-separated) that becomes the work where it
	// is, its files recorded as they are.
	Here string
}

type importPayload struct {
	WorkID int64      `json:"workId"`
	Mode   place.Mode `json:"mode"`
	// Source is the folder the items came from.
	Source string       `json:"source,omitempty"`
	Items  []ImportItem `json:"items"`
	// Here: the items stay where they are, in the work's folder.
	Here bool `json:"here,omitempty"`
}

// StartImport saves the work and its Bangumi data now, so it appears at
// once, and queues the file work.
func (s *Service) StartImport(ctx context.Context, req ImportRequest) (workID, jobID int64, err error) {
	if req.Here != "" {
		req.Mode = place.ModeMove // nothing is placed: the files are the library's own
	}
	if !req.Mode.Valid() {
		return 0, 0, library.ErrInvalidMode
	}
	if len(req.Items) == 0 {
		return 0, 0, library.ErrNothingToImport
	}
	lib, err := s.libRoot(ctx)
	if err != nil {
		return 0, 0, err
	}
	root := filepath.Clean(strings.TrimSpace(req.Source))
	if req.Here != "" {
		root = filepath.Join(lib, filepath.FromSlash(req.Here))
	}
	if !filepath.IsAbs(root) {
		return 0, 0, ErrSourceNotAbsolute
	}
	if req.Here == "" {
		if inLibrary, err := s.checkSource(ctx, root); err != nil {
			return 0, 0, err
		} else if inLibrary && req.Mode != place.ModeMove {
			return 0, 0, library.ErrMoveOnly
		}
	}
	numbers := map[float64]bool{}
	for _, it := range req.Items {
		if it.Number <= 0 || numbers[it.Number] {
			return 0, 0, ErrBadEpisodeNumber
		}
		numbers[it.Number] = true
		for _, p := range append([]string{it.Source}, it.Subtitles...) {
			if !library.Within(root, p) {
				return 0, 0, library.ErrOutsideSource
			}
		}
		if !IsVideo(it.Source) || slices.ContainsFunc(it.Subtitles, func(p string) bool { return !IsSubtitle(p) }) {
			return 0, 0, ErrNoVideos
		}
		if err := library.CheckWriting(ctx, append([]string{it.Source}, it.Subtitles...)...); err != nil {
			return 0, 0, err
		}
	}

	subj, err := s.bgm.Subject(ctx, req.SubjectID)
	if err != nil {
		return 0, 0, err
	}
	eps, err := s.bgm.Episodes(ctx, req.SubjectID)
	if err != nil {
		return 0, 0, err
	}
	w, err := s.workByBangumi(ctx, req.SubjectID)
	if err != nil {
		return 0, 0, err
	}
	if req.Here != "" && w != nil && !strings.EqualFold(w.folder, req.Here) {
		return 0, 0, ErrWorkElsewhere
	}
	var known *tmdb.Match
	if w != nil {
		known, workID = w.match, w.id
	}
	md := s.metadata(ctx, subj, eps, known)
	title := strings.TrimSpace(req.Title)
	custom := title != "" && title != md.title
	switch {
	case w != nil && (title == "" || title == w.title):
		// More episodes for a work: it keeps its name, typed or not.
		title, custom = "", w.custom
	case title == "":
		title = md.title
	}
	if workID, err = s.saveWork(ctx, workID, subj, eps, md, title, custom, root, req.Here); err != nil {
		return 0, 0, err
	}
	s.updateImages(ctx, workID, subj)
	if req.Here == "" {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`, modeSetting, string(req.Mode)); err != nil {
			return 0, 0, err
		}
	}
	subject := title
	if subject == "" {
		subject = w.title
	}
	jobID, err = s.jobs.Enqueue(ctx, importJobKind, subject,
		importPayload{WorkID: workID, Mode: req.Mode, Source: root, Items: req.Items, Here: req.Here != ""})
	return workID, jobID, err
}

// checkSource reports whether source is already inside the library.
func (s *Service) checkSource(ctx context.Context, source string) (bool, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return false, err
	}
	source = filepath.Clean(source)
	if !st.Configured || !library.Within(st.Root, source) {
		return false, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT folder FROM works`)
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
	return st.CheckSource(source, []string{st.AnimeDir}, taken)
}

// runImport places each file and records it on its episode. A file that
// fails does not stop the others; the job fails at the end listing them.
func (s *Service) runImport(ctx context.Context, job *jobs.Job, progress jobs.Progress) error {
	var p importPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return err
	}
	root, err := s.libRoot(ctx)
	if err != nil {
		return err
	}
	w, err := s.workByID(ctx, p.WorkID)
	if err != nil {
		return err
	}
	if !p.Here {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(w.folder), seasonFolder), 0o755); err != nil {
			return err
		}
	}
	importOne := s.importOne
	if p.Here {
		importOne = s.recordHere
	}

	sizes := make([]int64, len(p.Items))
	var total, done int64
	for i, it := range p.Items {
		if fi, err := os.Stat(it.Source); err == nil {
			sizes[i] = fi.Size()
			total += fi.Size()
		}
	}
	progress(0, int(total))

	var failed []string
	for i, it := range p.Items {
		if err := importOne(ctx, root, w, p.Mode, it, func(n int64) {
			done += n
			progress(int(done), int(total))
		}); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("episode not imported", "work", w.id, "episode", it.Number, "err", err)
			failed = append(failed, strconv.FormatFloat(it.Number, 'f', -1, 64))
		}
		// Links and renames report nothing while placing: count the file now.
		done = sumUpTo(sizes, i+1)
		progress(int(done), int(total))
	}
	if err := s.EnqueueAnalysis(ctx, w.id); err != nil {
		slog.Warn("analysis not queued", "work", w.id, "err", err)
	}
	if p.Mode == place.ModeMove && !p.Here && p.Source != "" && library.Within(filepath.Join(root, library.AnimeDir), p.Source) {
		place.RemoveEmptyDirs(p.Source) // what was dropped into anime and is now sorted
	}
	if len(failed) > 0 {
		return ErrEpisodesFailed.With("count", len(failed), "episodes", apperr.Names(failed))
	}
	return nil
}

func sumUpTo(sizes []int64, n int) int64 {
	var t int64
	for _, s := range sizes[:n] {
		t += s
	}
	return t
}

func (s *Service) importOne(ctx context.Context, root string, w *workRow, mode place.Mode, it ImportItem, copied func(int64)) error {
	rel := targetPath(w.folder, w.title, it.Number, it.Source)
	dst := filepath.Join(root, filepath.FromSlash(rel))

	// A move done on an earlier run has no source left, recorded or cut
	// short before it was: the file in place is recorded (again).
	moved := func(src, dst string) bool {
		_, srcErr := os.Stat(src)
		_, dstErr := os.Stat(dst)
		return mode == place.ModeMove && errors.Is(srcErr, fs.ErrNotExist) && dstErr == nil
	}
	// What the episode had before, to be put away if this replaces it.
	old, err := s.episodePaths(ctx, w.id, it.Number)
	if err != nil {
		return err
	}
	storage := place.StorageMove
	if !moved(it.Source, dst) {
		if _, err := os.Stat(it.Source); errors.Is(err, fs.ErrNotExist) {
			return errors.New("the source file is gone")
		}
		storage, err = place.Place(ctx, it.Source, dst, mode, copied)
		if errors.Is(err, place.ErrTaken) && slices.Contains(old, rel) {
			// A better file of the same type takes the old one's name: the
			// old one goes to the trash first, and comes back if the new
			// one cannot be put in (a copy that runs out of room). Cut
			// short after that, the episode is placed again on the next run.
			what := "anime-work-" + strconv.FormatInt(w.id, 10) + "-" + filepath.Base(dst)
			var trash string
			if trash, err = s.toTrash(ctx, dst, what); err != nil {
				return err
			}
			if storage, err = place.Place(ctx, it.Source, dst, mode, copied); err != nil && trash != "" {
				if _, statErr := os.Lstat(dst); errors.Is(statErr, fs.ErrNotExist) {
					_ = os.Rename(trash, dst)
				}
				return err
			}
		}
		if err != nil {
			return err
		}
	}
	fi, err := os.Stat(dst)
	if err != nil {
		return err
	}
	var subs []string
	for _, sub := range it.Subtitles {
		dst := filepath.Join(root, filepath.FromSlash(subtitleTarget(rel, it.Source, sub)))
		if slices.Contains(subs, dst) {
			continue // two sources that would get one name
		}
		if moved(sub, dst) {
			subs = append(subs, dst)
		} else if _, err := place.Place(ctx, sub, dst, mode, nil); err == nil {
			subs = append(subs, dst)
		}
	}
	var episodeID int64
	err = s.db.QueryRowContext(ctx, `INSERT INTO episodes
		(work_id, number, path, size_bytes, storage, source_path, added_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (work_id, number) DO UPDATE SET path = excluded.path, size_bytes = excluded.size_bytes,
			storage = excluded.storage, source_path = excluded.source_path,
			-- A better file for an episode that had one is not a new episode.
			added_at = CASE WHEN episodes.path IS NULL THEN excluded.added_at ELSE episodes.added_at END
		RETURNING id`,
		w.id, it.Number, rel, fi.Size(), string(storage), it.Source, time.Now().Unix()).Scan(&episodeID)
	if err != nil {
		return err
	}
	if err := s.setSubtitles(ctx, episodeID, root, subs); err != nil {
		return err
	}
	// A file of another type or name replaced: the old one would stay in
	// the folder unlisted. It goes to the trash; one still open stays.
	// Names compare in any case: on Windows one spelled otherwise is the
	// very file just placed.
	keepKey := func(p string) string { return strings.ToUpper(filepath.Clean(p)) }
	keep := map[string]bool{keepKey(dst): true}
	for _, sub := range subs {
		keep[keepKey(sub)] = true
	}
	for _, p := range old {
		abs := filepath.Join(root, filepath.FromSlash(p))
		if keep[keepKey(abs)] || !filepath.IsLocal(filepath.FromSlash(p)) {
			continue
		}
		what := "anime-episode-" + strconv.FormatInt(episodeID, 10) + "-" + filepath.Base(abs)
		if _, err := s.toTrash(ctx, abs, what); err != nil {
			slog.Warn("replaced file not put away", "episode", episodeID, "err", err)
		}
	}
	return nil
}

// recordHere records an item of a work made where its folder is: the file
// and its subtitles as they are, nothing placed. What the episode had
// before is the work's folder's too, and stays.
func (s *Service) recordHere(ctx context.Context, root string, w *workRow, _ place.Mode, it ImportItem, _ func(int64)) error {
	folder := filepath.Join(root, filepath.FromSlash(w.folder))
	for _, p := range append([]string{it.Source}, it.Subtitles...) {
		if !library.Within(folder, p) {
			return library.ErrOutsideSource
		}
	}
	fi, err := os.Stat(it.Source)
	if err != nil {
		return errors.New("the file is gone")
	}
	var subs []string
	for _, sub := range it.Subtitles {
		if _, err := os.Stat(sub); err == nil {
			subs = append(subs, sub)
		}
	}
	var episodeID int64
	err = s.db.QueryRowContext(ctx, `INSERT INTO episodes
		(work_id, number, path, size_bytes, storage, source_path, added_at)
		VALUES (?, ?, ?, ?, ?, '', ?)
		ON CONFLICT (work_id, number) DO UPDATE SET path = excluded.path, size_bytes = excluded.size_bytes,
			storage = excluded.storage, source_path = excluded.source_path,
			added_at = CASE WHEN episodes.path IS NULL THEN excluded.added_at ELSE episodes.added_at END
		RETURNING id`,
		w.id, it.Number, relTo(root, it.Source), fi.Size(), string(place.StorageMove), time.Now().Unix()).Scan(&episodeID)
	if err != nil {
		return err
	}
	return s.setSubtitles(ctx, episodeID, root, subs)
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

// episodePaths lists the files recorded for an episode, its video first,
// relative to the library folder; none for an episode without a file.
func (s *Service) episodePaths(ctx context.Context, workID int64, number float64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.path FROM episodes e WHERE e.work_id = ? AND e.number = ? AND e.path IS NOT NULL
		UNION ALL SELECT es.path FROM episode_subtitles es JOIN episodes e ON e.id = es.episode_id
		WHERE e.work_id = ? AND e.number = ?`, workID, number, workID, number)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}
