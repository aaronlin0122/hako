package manga

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/db"
)

// progressDB is a database with one user, for reading progress.
func progressDB(t *testing.T) *Service {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "hako.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Exec(`INSERT INTO users (id, username, display_name, password_hash, role, created_at)
		VALUES (1, 'a', 'a', 'x', 'admin', 0)`); err != nil {
		t.Fatal(err)
	}
	return &Service{db: conn}
}

// addSeries adds series id with vols ready volumes of pages pages, volume
// n's id being id*100+n.
func addSeries(t *testing.T, conn *sql.DB, id int64, vols, pages int) {
	t.Helper()
	if _, err := conn.Exec(`INSERT INTO manga (id, title, folder, created_at, updated_at) VALUES (?, ?, ?, 0, 0)`,
		id, fmt.Sprint("s", id), fmt.Sprint("f", id)); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= vols; n++ {
		if _, err := conn.Exec(`INSERT INTO manga_volumes (id, manga_id, number, name, path, format, size_bytes, storage,
			pages, view, added_at) VALUES (?, ?, ?, ?, ?, 'zip', 1, 'copy', ?, 'ready', 0)`,
			id*100+int64(n), id, n, fmt.Sprint("v", n), fmt.Sprint("f", id, "/v", n), pages); err != nil {
			t.Fatal(err)
		}
	}
}

func setProgress(t *testing.T, conn *sql.DB, vol int64, page int, finished bool, at int64) {
	t.Helper()
	if _, err := conn.Exec(`INSERT INTO manga_progress (user_id, volume_id, page, finished, updated_at)
		VALUES (1, ?, ?, ?, ?)`, vol, page, finished, at); err != nil {
		t.Fatal(err)
	}
}

// TestContinueReading checks which volume, and page, 繼續閱讀 offers.
func TestContinueReading(t *testing.T) {
	ctx := context.Background()
	t.Run("series read to the end take no place", func(t *testing.T) {
		s := progressDB(t)
		addSeries(t, s.db, 13, 2, 10)
		setProgress(t, s.db, 1301, 4, false, 1000)
		for i := int64(1); i <= continueMax; i++ {
			addSeries(t, s.db, i, 1, 10)
			setProgress(t, s.db, i*100+1, 9, true, 2000+i)
		}
		h, err := s.Home(ctx, 1, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(h.Continue) != 1 || h.Continue[0].Volume.ID != 1301 {
			t.Errorf("continue = %+v, want series 13", h.Continue)
		}
	})
	cases := []struct {
		name     string
		progress [][3]int64 // volume, page, finished
		want     int64
		page     int
	}{
		{"resume", [][3]int64{{101, 99, 1}, {102, 30, 0}}, 102, 30},
		{"next keeps its place", [][3]int64{{102, 30, 0}, {101, 99, 1}}, 102, 30},
		{"read again part way", [][3]int64{{101, 99, 1}, {102, 99, 1}, {103, 99, 1}, {101, 50, 1}}, 101, 50},
		{"read again to the end", [][3]int64{{101, 99, 1}, {102, 99, 1}, {103, 99, 1}, {101, 99, 1}}, 102, 0},
		{"all read", [][3]int64{{101, 99, 1}, {102, 99, 1}, {103, 99, 1}}, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := progressDB(t)
			addSeries(t, s.db, 1, 3, 100)
			for i, p := range c.progress {
				if _, err := s.db.Exec(`INSERT INTO manga_progress (user_id, volume_id, page, finished, updated_at)
					VALUES (1, ?, ?, ?, ?) ON CONFLICT DO UPDATE SET page = excluded.page, finished = excluded.finished,
					updated_at = excluded.updated_at`, p[0], p[1], p[2], 1000+i); err != nil {
					t.Fatal(err)
				}
			}
			h, err := s.Home(ctx, 1, true)
			if err != nil {
				t.Fatal(err)
			}
			d, err := s.Series(ctx, 1, 1)
			if err != nil {
				t.Fatal(err)
			}
			if c.want == 0 {
				if len(h.Continue) != 0 {
					t.Errorf("continue = %+v, want none", h.Continue)
				}
				return
			}
			if len(h.Continue) != 1 || h.Continue[0].Volume.ID != c.want || h.Continue[0].Page != c.page {
				t.Errorf("continue = %+v, want volume %d page %d", h.Continue, c.want, c.page)
			}
			if d.Next == nil || d.Next.Volume.ID != c.want {
				t.Errorf("series next = %+v, want volume %d", d.Next, c.want)
			}
		})
	}
}

// TestMarkReadLeavesNoPlace: a volume marked read part way is not taken
// for one being read again.
func TestMarkReadLeavesNoPlace(t *testing.T) {
	ctx := context.Background()
	s := progressDB(t)
	addSeries(t, s.db, 1, 2, 100)
	setProgress(t, s.db, 101, 30, false, 1000)
	if err := s.SetRead(ctx, 1, 101, true); err != nil {
		t.Fatal(err)
	}
	h, err := s.Home(ctx, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Continue) != 1 || h.Continue[0].Volume.ID != 102 {
		t.Errorf("continue = %+v, want volume 102", h.Continue)
	}
}

func TestHideFromContinue(t *testing.T) {
	ctx := context.Background()
	s := progressDB(t)
	addSeries(t, s.db, 1, 2, 10)
	setProgress(t, s.db, 101, 4, false, 1000)
	if err := s.HideFromContinue(ctx, 1, 1); err != nil {
		t.Fatal(err)
	}
	h, err := s.Home(ctx, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Continue) != 0 {
		t.Errorf("after hiding, continue = %+v, want none", h.Continue)
	}
	if len(h.Series) != 1 {
		t.Errorf("hiding took the series off the shelf: %+v", h.Series)
	}
	// Reading again brings it back.
	time.Sleep(2 * time.Millisecond)
	if err := s.SaveProgress(ctx, 1, 101, 5, false); err != nil {
		t.Fatal(err)
	}
	if h, err = s.Home(ctx, 1, true); err != nil {
		t.Fatal(err)
	}
	if len(h.Continue) != 1 || h.Continue[0].Page != 5 {
		t.Errorf("after reading again, continue = %+v, want volume 101 at page 5", h.Continue)
	}
	if err := s.HideFromContinue(ctx, 1, 99); !errors.Is(err, ErrSeriesNotFound) {
		t.Errorf("hiding a missing series: %v", err)
	}
}

func TestSetNumberTaken(t *testing.T) {
	ctx := context.Background()
	s := progressDB(t)
	addSeries(t, s.db, 1, 2, 10)
	addSeries(t, s.db, 2, 1, 10)
	if err := s.SetNumber(ctx, 102, 1); !errors.Is(err, ErrNumberTaken) {
		t.Errorf("another volume's number: %v", err)
	}
	// The same number in another series, its own again, or none, is fine.
	for _, n := range []float64{2, 1.5, 0} {
		if err := s.SetNumber(ctx, 102, n); err != nil {
			t.Errorf("%v: %v", n, err)
		}
	}
	if err := s.SetNumber(ctx, 201, 1); err != nil {
		t.Errorf("series 2: %v", err)
	}
}

func TestMatching(t *testing.T) {
	ctx := context.Background()
	s := progressDB(t)
	addSeries(t, s.db, 1, 0, 0)
	addSeries(t, s.db, 2, 0, 0)
	if _, err := s.db.Exec(`UPDATE manga SET title = '學生會長', authors = '某作者' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE manga SET original_title = 'Gakuseikai' WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string][]int64{"学生会": {1}, "作者": {1}, "gakusei": {2}, "f2": {2}, "無": {}} {
		got, err := s.Matching(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%q: %v, want %v", q, got, want)
		}
	}
}
