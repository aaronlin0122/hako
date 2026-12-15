package anime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aaronlin0122/hako/internal/atomicfile"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/place"
)

// The fonts attached to videos are kept once each in a shared folder,
// named by their content. Episodes of one release mostly carry the same
// fonts, often megabytes of them, and the browser then fetches each once
// rather than once an episode.
const fontsDir = "fonts"

// fontIndex lists, in the episode's cache, the stored names of its fonts.
const fontIndex = "fonts.json"

var (
	storedFontName = regexp.MustCompile(`^[0-9a-f]{64}(\.[a-z0-9]{1,5})?$`)
	plainExt       = regexp.MustCompile(`^\.[a-z0-9]{1,5}$`)
)

// FontFile returns a stored font by the name Playback gave it.
func (s *Service) FontFile(name string) (string, error) {
	if !storedFontName.MatchString(name) {
		return "", ErrNoSuchTrack
	}
	path := filepath.Join(s.mediaDir, fontsDir, name)
	if _, err := os.Stat(path); err != nil {
		return "", ErrNoSuchTrack
	}
	return path, nil
}

// storedFonts returns the stored names of the fonts attached to the
// episode's video, storing them the first time.
func (s *Service) storedFonts(ctx context.Context, f *episodeFile, info *media.Info) ([]string, error) {
	if len(info.Fonts) == 0 {
		return nil, nil
	}
	index := filepath.Join(s.cacheDir(f.id), fontIndex)
	if err := s.ensure(ctx, index, func(ctx context.Context) error { return s.storeFonts(ctx, f, info, index) }); err != nil {
		return nil, err
	}
	names, err := s.readFontIndex(index)
	if err == nil {
		return names, nil
	}
	// The shared folder was cleared, or the index is damaged: store again.
	if err := os.Remove(index); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := s.ensure(ctx, index, func(ctx context.Context) error { return s.storeFonts(ctx, f, info, index) }); err != nil {
		return nil, err
	}
	return s.readFontIndex(index)
}

// readFontIndex reads an episode's font names, failing when one of the
// fonts is no longer stored.
func (s *Service) readFontIndex(index string) ([]string, error) {
	raw, err := os.ReadFile(index)
	if err != nil {
		return nil, err
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err != nil {
		return nil, err
	}
	for _, name := range names {
		if _, err := s.FontFile(name); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// storeFonts extracts the episode's fonts, moves each into the shared
// folder under the hash of its content, and writes the episode's index.
func (s *Service) storeFonts(ctx context.Context, f *episodeFile, info *media.Info, index string) error {
	tmp := filepath.Join(s.cacheDir(f.id), "fonts")
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := s.tools().ExtractFonts(ctx, f.video, info.Fonts, tmp); err != nil {
		return err
	}
	store := filepath.Join(s.mediaDir, fontsDir)
	if err := os.MkdirAll(store, 0o755); err != nil {
		return err
	}
	names := []string{}
	for _, font := range info.Fonts {
		path := filepath.Join(tmp, media.FontFileName(font))
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		name := hex.EncodeToString(sum[:]) + fontExt(font.Filename)
		if slices.Contains(names, name) {
			continue
		}
		dst := filepath.Join(store, name)
		// Stored already, perhaps unused for days: touched, the daily prune
		// leaves it alone while this index is written.
		now := time.Now()
		if err := os.Chtimes(dst, now, now); err != nil {
			// Another episode may store the same font at the same moment;
			// either copy will do.
			if err := os.Rename(path, dst); err != nil {
				if _, statErr := os.Stat(dst); statErr != nil {
					return err
				}
			}
		}
		names = append(names, name)
	}
	data, err := json.Marshal(names)
	if err != nil {
		return err
	}
	return atomicfile.Write(index, data)
}

// PruneCaches removes what was made from episode files no longer in the
// library: an analysis still running as its episode was removed can write
// it again after the removal cleared it.
func (s *Service) PruneCaches(ctx context.Context) error {
	caches, err := os.ReadDir(s.mediaDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, c := range caches {
		id, err := strconv.ParseInt(c.Name(), 10, 64)
		if !c.IsDir() || err != nil {
			continue
		}
		unlock := s.lock(id)
		var kept bool
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM episodes WHERE id = ? AND path IS NOT NULL)`, id).
			Scan(&kept)
		if err == nil && !kept {
			err = os.RemoveAll(s.cacheDir(id))
		}
		unlock()
		if err != nil {
			return err
		}
	}
	return nil
}

// PruneFonts removes stored fonts that no episode lists any more, as when
// their works were removed. A font stored in the last day is kept, since an
// episode storing it may not have written its index yet; and an episode
// whose font went missing stores it again on its next play.
func (s *Service) PruneFonts(now time.Time) error {
	store := filepath.Join(s.mediaDir, fontsDir)
	stored, err := os.ReadDir(store)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	caches, err := os.ReadDir(s.mediaDir)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, c := range caches {
		if !c.IsDir() || c.Name() == fontsDir {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.mediaDir, c.Name(), fontIndex))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var names []string
		if err := json.Unmarshal(raw, &names); err != nil {
			// A damaged index is written again on its episode's next play;
			// until then it keeps nothing.
			continue
		}
		for _, name := range names {
			used[name] = true
		}
	}
	for _, e := range stored {
		if used[e.Name()] || !storedFontName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < 24*time.Hour {
			continue
		}
		// A font someone is fetching cannot be removed on Windows; the next
		// day's run takes it.
		if err := os.Remove(filepath.Join(store, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) &&
			!errors.Is(place.InUse(err), place.ErrInUse) {
			return err
		}
	}
	return nil
}

// fontExt is the font file's extension, lower case, when it is a plain one.
func fontExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(strings.ReplaceAll(filename, "\\", "/")))
	if plainExt.MatchString(ext) {
		return ext
	}
	return ""
}
