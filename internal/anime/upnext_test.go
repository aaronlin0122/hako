package anime

import (
	"context"
	"testing"
	"time"
)

// TestUpNext checks where a viewer picks up, on the work's page and in
// continue watching alike.
func TestUpNext(t *testing.T) {
	cases := []struct {
		name string
		// saves are the episodes watched, in order: number and seconds of 1440.
		saves []struct{ n, at float64 }
		// gone are the episodes whose file is gone since.
		gone []float64
		// marked is an episode marked watched by hand after the saves, or 0.
		marked float64
		// want is the episode offered and where, or 0 for none in continue watching.
		want, at float64
	}{
		{name: "resume", saves: saves(1, 1440, 2, 600), want: 2, at: 600},
		{name: "next after finished", saves: saves(1, 1440), want: 2},
		{name: "next keeps its place", saves: saves(2, 700, 1, 1440), want: 2, at: 700},
		{name: "all watched", saves: saves(1, 1440, 2, 1440, 3, 1440, 4, 1440, 5, 1440)},
		{name: "watching again", saves: saves(1, 1440, 2, 1440, 3, 1440, 4, 1440, 5, 1440, 1, 1440), want: 2},
		{name: "stopped watching again", saves: saves(1, 1440, 2, 1440, 3, 1440, 4, 1440, 5, 1440, 2, 600), want: 2, at: 600},
		{name: "file gone", saves: saves(1, 1440, 2, 600), gone: []float64{2}, want: 3},
		{name: "skipped one marked", saves: saves(1, 1440, 2, 1440, 4, 1440, 5, 600), marked: 3, want: 5, at: 600},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			ids := map[float64]int64{}
			if _, err := f.db.Exec(`INSERT INTO works (id, title, folder, created_at, updated_at) VALUES (7, 'W', 'W', 0, 0)`); err != nil {
				t.Fatal(err)
			}
			for _, n := range []float64{1, 2, 3, 4, 5} {
				res, err := f.db.Exec(`INSERT INTO episodes (work_id, number, path, added_at, duration_seconds)
					VALUES (7, ?, 'W/' || ?, 0, 1440)`, n, n)
				if err != nil {
					t.Fatal(err)
				}
				ids[n], _ = res.LastInsertId()
			}
			for _, s := range c.saves {
				time.Sleep(2 * time.Millisecond)
				if err := f.svc.SaveProgress(ctx, f.user, ids[s.n], s.at, 1440); err != nil {
					t.Fatal(err)
				}
			}
			if c.marked != 0 {
				time.Sleep(2 * time.Millisecond)
				if err := f.svc.MarkWatched(ctx, f.user, ids[c.marked], true, false); err != nil {
					t.Fatal(err)
				}
			}
			for _, n := range c.gone {
				if _, err := f.db.Exec(`UPDATE episodes SET path = NULL WHERE id = ?`, ids[n]); err != nil {
					t.Fatal(err)
				}
			}
			home, err := f.svc.Home(ctx, f.user, false)
			if err != nil {
				t.Fatal(err)
			}
			w, err := f.svc.Work(ctx, 7, f.user)
			if err != nil {
				t.Fatal(err)
			}
			if c.want == 0 {
				if len(home.Continue) != 0 || w.Resume {
					t.Errorf("continue %+v, work resumes %v at %+v; want none", home.Continue, w.Resume, w.Next)
				}
				return
			}
			if len(home.Continue) != 1 {
				t.Fatalf("continue %+v, want episode %v", home.Continue, c.want)
			}
			if got := home.Continue[0]; got.Episode.ID != ids[c.want] || got.Position != c.at {
				t.Errorf("continue: episode %v at %v, want %v at %v", got.Episode.Number, got.Position, c.want, c.at)
			}
			if !w.Resume || w.Next == nil || w.Next.ID != ids[c.want] {
				t.Errorf("work page: resume %v at %+v, want episode %v", w.Resume, w.Next, c.want)
			}
		})
	}
}

func saves(pairs ...float64) []struct{ n, at float64 } {
	var out []struct{ n, at float64 }
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, struct{ n, at float64 }{pairs[i], pairs[i+1]})
	}
	return out
}
