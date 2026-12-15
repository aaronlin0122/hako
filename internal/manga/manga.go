// Package manga is the manga library: series and their volumes, imported
// from files in any form the comic package reads, read online from the
// smaller pages made of them, and how far each user has read.
package manga

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/bangumi"
	"github.com/aaronlin0122/hako/internal/comic"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/library"
	"github.com/aaronlin0122/hako/internal/place"
)

// Errors shown to the user.
var (
	ErrSeriesNotFound = apperr.New(apperr.NotFound, "manga_not_found")
	ErrVolumeNotFound = apperr.New(apperr.NotFound, "volume_not_found")
	ErrPageNotFound   = apperr.New(apperr.NotFound, "page_not_found")
	// ErrNumberTaken means another volume of the series has that number.
	ErrNumberTaken = apperr.New(apperr.Conflict, "volume_number_taken")
	// ErrNotReady means a volume's pages are still being made, or could
	// not be.
	ErrNotReady = apperr.New(apperr.Conflict, "volume_not_ready")
)

// Service manages the manga library.
type Service struct {
	db   *sql.DB
	lib  *library.Service
	bgm  *bangumi.Client
	jobs *jobs.Runner
	// uploads are friends' manga uploads, which the admin imports.
	uploads Uploads
	// coverDir holds each series' cover, outside the library: it is made
	// from it. Volumes' views are in the library's PagesDir; oldViewDir is
	// where they were made before, which MovePages empties.
	coverDir   string
	oldViewDir string
	viewExe    string
}

// Uploads are friends' manga uploads waiting for the admin, each a folder
// in the library to import from.
type Uploads interface {
	// MangaUploads returns their folders by id.
	MangaUploads(ctx context.Context) (map[int64]string, error)
	// FinishMangaUpload takes away one whose volumes were imported.
	FinishMangaUpload(ctx context.Context, id int64) error
	// SettleMangaUpload takes away one made a series where it is, its
	// files kept.
	SettleMangaUpload(ctx context.Context, id int64) error
}

// Options are what a Service needs besides the database.
type Options struct {
	Library  *library.Service
	Bangumi  *bangumi.Client
	Jobs     *jobs.Runner
	Uploads  Uploads
	CoverDir string
	// OldViewDir is where volumes' views were kept before they moved to
	// the library's drive.
	OldViewDir string
	// ViewExe is the hako that makes volumes' views, each in a process of
	// its own (comic.BuildViewApart); empty makes them in this one.
	ViewExe string
}

// NewService returns a Service and registers its jobs with opts.Jobs.
func NewService(db *sql.DB, opts Options) *Service {
	s := &Service{db: db, lib: opts.Library, bgm: opts.Bangumi, jobs: opts.Jobs, uploads: opts.Uploads,
		coverDir: opts.CoverDir, oldViewDir: opts.OldViewDir, viewExe: opts.ViewExe}
	s.jobs.Handle(importJobKind, s.runImport)
	s.jobs.Handle(viewJobKind, s.runView)
	s.jobs.OnRetry(viewJobKind, s.retryView)
	return s
}

// Search finds books on Bangumi.
func (s *Service) Search(ctx context.Context, keyword string) ([]bangumi.Subject, error) {
	return s.bgm.Search(ctx, bangumi.Book, keyword, 20)
}

// root is the library root, which series' folders and volumes' files are
// stored relative to.
func (s *Service) root(ctx context.Context) (string, error) {
	st, err := s.lib.Status(ctx)
	if err != nil {
		return "", err
	}
	if !st.Configured {
		return "", library.ErrNotSet
	}
	return st.Root, nil
}

// abs is a path stored relative to the library root, as a full path.
func abs(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

// FolderName is a series' folder: its title, and the year it began.
func FolderName(title, date string) string {
	name := place.SafeName(title)
	if len(date) >= 4 {
		name += " (" + date[:4] + ")"
	}
	return name
}

// volumeMarks find a volume's number by what marks it as one: 第3卷, 3巻,
// Vol.03, v03, 第12話. The first that matches wins.
var volumeMarks = []*regexp.Regexp{
	regexp.MustCompile(`第\s*(\d+(?:\.\d+)?)\s*[卷巻冊集話话回]`),
	regexp.MustCompile(`(\d+(?:\.\d+)?)\s*[卷巻冊]`),
	regexp.MustCompile(`[卷巻]\s*(\d+(?:\.\d+)?)`),
	regexp.MustCompile(`(?i)(?:\b(?:vol(?:ume)?|v|ch(?:apter)?)\.?|#)\s*(\d+(?:\.\d+)?)`),
}

// bracketed is a part of a name in brackets.
var bracketed = regexp.MustCompile(`[\[(（【][^\])）】]*[\])）】]`)

// lastNumber is a name's last run of digits, as in "One Piece 001".
var lastNumber = regexp.MustCompile(`(\d+(?:\.\d+)?)\D*$`)

// ParseVolume finds a volume's number in its file or folder name. A
// number that is likely a year or a resolution is not one.
func ParseVolume(name string) (float64, bool) {
	if comic.IsVolumeFile(name) {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	for _, re := range volumeMarks {
		if m := re.FindStringSubmatch(name); m != nil {
			return number(m[1])
		}
	}
	// Brackets hold groups, scanners and years: look outside them.
	bare := bracketed.ReplaceAllString(name, " ")
	if m := lastNumber.FindStringSubmatch(bare); m != nil {
		return number(m[1])
	}
	return 0, false
}

func number(s string) (float64, bool) {
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n <= 0 || n >= 1000 {
		return 0, false
	}
	return n, true
}

type seriesRow struct {
	id     int64
	title  string
	folder string
	r18    bool
}

func (s *Service) seriesByID(ctx context.Context, id int64) (*seriesRow, error) {
	var r seriesRow
	err := s.db.QueryRowContext(ctx, `SELECT id, title, folder, r18 FROM manga WHERE id = ?`, id).Scan(&r.id, &r.title, &r.folder, &r.r18)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSeriesNotFound
	}
	return &r, err
}

func (s *Service) seriesByBangumi(ctx context.Context, subjectID int64) (*seriesRow, error) {
	var r seriesRow
	err := s.db.QueryRowContext(ctx, `SELECT id, title, folder, r18 FROM manga WHERE bangumi_id = ?`, subjectID).
		Scan(&r.id, &r.title, &r.folder, &r.r18)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}
