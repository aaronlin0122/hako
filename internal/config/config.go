// Package config holds the settings hako needs before the database is open:
// where its data lives and which address it listens on.
package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// Config is resolved once at start-up from flags and environment variables.
type Config struct {
	// DataDir holds the database, covers, cache and logs. It is kept apart
	// from the media library; uploads waiting for review stay on the
	// library's volume so publishing them is a rename.
	DataDir string
	// Addr is the HTTP listen address, e.g. ":8080", for this computer, the
	// home network and Tailscale.
	Addr string
	// HTTPSAddr is where friends connect from the internet, ":443" unless
	// changed; "" turns it off. The router forwards TCP 443 here.
	HTTPSAddr string
}

// Default returns the settings used when no flag or environment variable is given.
func Default() Config {
	return Config{
		DataDir:   envOr("HAKO_DATA", defaultDataDir()),
		Addr:      envOr("HAKO_ADDR", ":8080"),
		HTTPSAddr: envOrEmpty("HAKO_HTTPS_ADDR", ":443"),
	}
}

// DBPath is the SQLite database file.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "hako.db") }

// PosterDir caches work posters downloaded from Bangumi.
func (c Config) PosterDir() string { return filepath.Join(c.DataDir, "cache", "posters") }

// BackdropDir caches work backdrops downloaded from TMDB.
func (c Config) BackdropDir() string { return filepath.Join(c.DataDir, "cache", "backdrops") }

// MediaDir caches what is made from episode files: subtitles, fonts,
// thumbnails and storyboards.
func (c Config) MediaDir() string { return filepath.Join(c.DataDir, "cache", "media") }

// StreamDir holds HLS segments while they are being watched. It is emptied
// on every start.
func (c Config) StreamDir() string { return filepath.Join(c.DataDir, "cache", "stream") }

// MangaCoverDir caches manga covers, from Bangumi or a volume's first page.
func (c Config) MangaCoverDir() string { return filepath.Join(c.DataDir, "cache", "manga-covers") }

// OldMangaPageDir is where the pages of each manga volume made to read
// online were kept before they moved to the library's drive.
func (c Config) OldMangaPageDir() string { return filepath.Join(c.DataDir, "cache", "manga-pages") }

// CoverDir holds the cover images of resources.
func (c Config) CoverDir() string { return filepath.Join(c.DataDir, "covers") }

// CertDir holds the HTTPS certificates for the public address.
func (c Config) CertDir() string { return filepath.Join(c.DataDir, "certs") }

// LogDir holds hako's own log files.
func (c Config) LogDir() string { return filepath.Join(c.DataDir, "logs") }

// FFmpegState remembers which ffmpeg build hako installed.
func (c Config) FFmpegState() string { return filepath.Join(c.DataDir, "ffmpeg.json") }

// DownloadDir holds an ffmpeg build while it is checked.
func (c Config) DownloadDir() string { return filepath.Join(c.DataDir, "cache", "download") }

func defaultDataDir() string {
	if runtime.GOOS == "windows" {
		if pd := os.Getenv("ProgramData"); pd != "" {
			return filepath.Join(pd, "hako")
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "hako")
	}
	return "hako-data"
}

// envOrEmpty is envOr, except that a variable set to "" means "".
func envOrEmpty(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
