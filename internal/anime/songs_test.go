package anime

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/aaronlin0122/hako/internal/audioprint"
	"github.com/aaronlin0122/hako/internal/jobs"
	"github.com/aaronlin0122/hako/internal/media"
	"github.com/aaronlin0122/hako/internal/place"
)

// sound makes made-up audio for the tests, at audioprint.SampleRate.
type sound struct{ r *rand.Rand }

// song is a tune: chords with overtones over a beat.
func (s sound) song(seconds float64) []float64 {
	out := make([]float64, int(seconds*audioprint.SampleRate))
	for i := 0; i < len(out); {
		n := int((0.2 + s.r.Float64()*0.4) * audioprint.SampleRate)
		var notes []float64
		for range 3 {
			notes = append(notes, 110*math.Pow(2, float64(s.r.IntN(36))/12))
		}
		for k := 0; k < n && i < len(out); k, i = k+1, i+1 {
			t := float64(i) / audioprint.SampleRate
			for _, f := range notes {
				for h := 1.0; h <= 6; h++ {
					out[i] += math.Sin(2*math.Pi*f*h*t) / h
				}
			}
			out[i] += s.r.NormFloat64() * math.Exp(-math.Mod(t, 0.5)*30) * 2
		}
	}
	return out
}

// talk is anything but a song: noise in bursts.
func (s sound) talk(seconds float64) []float64 {
	out := make([]float64, int(seconds*audioprint.SampleRate))
	var lp float64
	for i := range out {
		lp += (s.r.NormFloat64() - lp) * 0.3
		out[i] = lp * (1 + math.Sin(float64(i)/900)) * 2
	}
	return out
}

func fingerprint(parts ...[]float64) []uint32 {
	var pcm []int16
	for _, p := range parts {
		for _, v := range p {
			pcm = append(pcm, int16(max(-32000, min(32000, v*3000))))
		}
	}
	return audioprint.Hashes(pcm)
}

func TestFindSongs(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(5, 6))}
	op, ed := s.song(30), s.song(30)
	const tailStart = 1200
	eps := []printedEpisode{
		// The first episode has no opening, and ends with the opening song.
		{id: 1, head: fingerprint(s.talk(75)), tail: fingerprint(s.talk(15), op, s.talk(30)), tailStart: tailStart},
		{id: 2, head: fingerprint(s.talk(10), op, s.talk(35)), tail: fingerprint(s.talk(20), ed, s.talk(25)), tailStart: tailStart},
		// A chapter mark a little before the opening, where it really starts.
		{id: 3, head: fingerprint(s.talk(22), op, s.talk(23)), tail: fingerprint(s.talk(15), ed, s.talk(30)), tailStart: tailStart,
			cuts: []float64{0, 21.5}},
		// Only two thirds of the opening, under the story: not skipped without asking.
		{id: 4, head: fingerprint(s.talk(5), op[:len(op)*2/3], s.talk(50)), tail: fingerprint(s.talk(25), ed, s.talk(20)),
			tailStart: tailStart},
		// The whole opening song, but over a finale's climax long after an
		// opening plays: not skipped without asking.
		{id: 5, head: fingerprint(s.talk(150), op, s.talk(5)), tail: fingerprint(s.talk(20), ed, s.talk(25)),
			tailStart: tailStart},
	}
	found := findAll(t, eps)

	near := func(got *Span, start, end float64) bool {
		return got != nil && math.Abs(got.Start-start) <= 0.5 && math.Abs(got.End-end) <= 0.5
	}
	if found[0].opening != nil {
		t.Errorf("episode 1 has an opening: %+v", found[0].opening)
	}
	if !near(found[0].ending, tailStart+15, tailStart+45) {
		t.Errorf("episode 1 ending: %+v", found[0].ending)
	}
	for i, want := range []struct {
		opening, ending [2]float64
		auto            bool
	}{
		1: {[2]float64{10, 40}, [2]float64{tailStart + 20, tailStart + 50}, true},
		2: {[2]float64{21.5, 52}, [2]float64{tailStart + 15, tailStart + 45}, true},
		3: {[2]float64{5, 25}, [2]float64{tailStart + 25, tailStart + 55}, false},
		4: {[2]float64{150, 180}, [2]float64{tailStart + 20, tailStart + 50}, false},
	} {
		if i == 0 {
			continue
		}
		f := found[i]
		if !near(f.opening, want.opening[0], want.opening[1]) || f.openingAuto != want.auto {
			t.Errorf("episode %d opening: %+v auto %v, want %v auto %v", i+1, f.opening, f.openingAuto, want.opening, want.auto)
		}
		if !near(f.ending, want.ending[0], want.ending[1]) {
			t.Errorf("episode %d ending: %+v, want %v", i+1, f.ending, want.ending)
		}
	}
}

// findAll finds the songs of every episode.
func findAll(t *testing.T, eps []printedEpisode) []foundSongs {
	t.Helper()
	found := make([]foundSongs, len(eps))
	redo := make([]bool, len(eps))
	for i := range redo {
		redo[i] = true
	}
	if err := findSongs(t.Context(), eps, found, redo); err != nil {
		t.Fatal(err)
	}
	return found
}

// TestFindSongsAgain finds the songs of some episodes again, the others
// keeping theirs, as when one is added: the same as finding them all.
func TestFindSongsAgain(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(9, 10))}
	op, ed := s.song(30), s.song(30)
	var eps []printedEpisode
	for i, at := range []float64{10, 25, 5, 40, 15} {
		eps = append(eps, printedEpisode{id: int64(i + 1), head: fingerprint(s.talk(at), op, s.talk(60-at)),
			tail: fingerprint(s.talk(at), ed, s.talk(50-at)), tailStart: 1000})
	}
	all := findAll(t, eps)
	found := slices.Clone(all)
	redo := []bool{false, false, true, true, true}
	if err := findSongs(t.Context(), eps, found, redo); err != nil {
		t.Fatal(err)
	}
	for i := range all {
		if !reflect.DeepEqual(found[i], all[i]) {
			t.Errorf("episode %d: %+v, found with all: %+v", i+1, found[i], all[i])
		}
	}
}

// TestRecapIsNotAnEnding gives an episode without an ending whose last
// scene the next episode opens with: that is not its ending.
func TestRecapIsNotAnEnding(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(11, 12))}
	op, ed, scene := s.song(30), s.song(30), s.talk(25)
	eps := []printedEpisode{
		{id: 1, head: fingerprint(s.talk(10), op, s.talk(30)), tail: fingerprint(s.talk(30), scene), tailStart: 1000},
		{id: 2, head: fingerprint(scene, s.talk(5), op, s.talk(10)), tail: fingerprint(s.talk(10), ed, s.talk(10)),
			tailStart: 1000},
		{id: 3, head: fingerprint(s.talk(20), op, s.talk(20)), tail: fingerprint(s.talk(15), ed, s.talk(5)),
			tailStart: 1000},
	}
	found := findAll(t, eps)
	if found[0].ending != nil {
		t.Errorf("episode 1 ending: %+v", found[0].ending)
	}
	if found[1].opening == nil || math.Abs(found[1].opening.Start-30) > 0.5 {
		t.Errorf("episode 2 opening: %+v", found[1].opening)
	}
}

// writeWAV writes samples, made as sound makes them, as a 16-bit mono WAV.
func writeWAV(t *testing.T, path string, parts ...[]float64) {
	t.Helper()
	var pcm []byte
	for _, p := range parts {
		for _, v := range p {
			pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(max(-32000, min(32000, v*3000)))))
		}
	}
	h := []byte("RIFF....WAVEfmt ")
	h = binary.LittleEndian.AppendUint32(h, 16)
	h = binary.LittleEndian.AppendUint16(h, 1) // PCM
	h = binary.LittleEndian.AppendUint16(h, 1) // mono
	h = binary.LittleEndian.AppendUint32(h, audioprint.SampleRate)
	h = binary.LittleEndian.AppendUint32(h, audioprint.SampleRate*2)
	h = binary.LittleEndian.AppendUint16(h, 2)
	h = binary.LittleEndian.AppendUint16(h, 16)
	h = append(h, "data"...)
	h = binary.LittleEndian.AppendUint32(h, uint32(len(pcm)))
	binary.LittleEndian.PutUint32(h[4:], uint32(len(h)-8+len(pcm)))
	if err := os.WriteFile(path, append(h, pcm...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSongsFoundOnImport imports three episodes, as short as are listened
// to, that share an opening and an ending, each at its own time, and
// checks that analysis finds both in each, for the player and for the
// admin.
func TestSongsFoundOnImport(t *testing.T) {
	tools, err := media.FindTools(t.Context())
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	f := newFixture(t)
	f.svc.UseTools(tools, nil)
	ctx := context.Background()
	s := sound{rand.New(rand.NewPCG(7, 8))}
	op, ed := s.song(30), s.song(30)
	// Where each episode's opening and ending start; each runs 301 seconds.
	const length = 301
	at := [][2]float64{{20, 200}, {40, 190}, {10, 230}}
	if err := os.MkdirAll(f.src, 0o755); err != nil {
		t.Fatal(err)
	}
	var items []ImportItem
	for i, a := range at {
		wav := filepath.Join(t.TempDir(), "sound.wav")
		writeWAV(t, wav, s.talk(a[0]), op, s.talk(a[1]-a[0]-30), ed, s.talk(length-a[1]-30))
		video := filepath.Join(f.src, fmt.Sprintf("a - %02d.mkv", i+1))
		out, err := exec.Command(tools.FFmpeg, "-v", "error", "-f", "lavfi", "-i", fmt.Sprintf("color=c=gray:s=32x18:r=1:d=%d", length),
			"-i", wav, "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "flac", "-shortest", video).CombinedOutput()
		if err != nil {
			t.Fatalf("ffmpeg: %v: %s", err, out)
		}
		items = append(items, ImportItem{Source: video, Number: float64(i + 1)})
	}
	workID, jobID, err := f.svc.StartImport(ctx, ImportRequest{SubjectID: 400602, Source: f.src, Mode: place.ModeLink,
		Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if j := f.runJobs(t, jobID); j.Status != jobs.Done {
		t.Fatalf("import: %+v", j)
	}
	if j := f.runJobs(t, jobID+1); j.Kind != analyzeJobKind || j.Status != jobs.Done {
		t.Fatalf("analysis: %+v", j)
	}

	songs, err := f.svc.WorkSongs(ctx, workID)
	if err != nil {
		t.Fatal(err)
	}
	near := func(got *Span, start float64) bool {
		return got != nil && math.Abs(got.Start-start) <= 0.6 && math.Abs(got.End-start-30) <= 0.6
	}
	for i, e := range songs {
		if e.OpeningFrom != SongFromEar || !near(e.Opening, at[i][0]) || !e.Opening.Auto {
			t.Errorf("episode %d opening: %+v from %s, want %v", i+1, e.Opening, e.OpeningFrom, at[i][0])
		}
		if e.EndingFrom != SongFromEar || !near(e.Ending, at[i][1]) {
			t.Errorf("episode %d ending: %+v from %s, want %v", i+1, e.Ending, e.EndingFrom, at[i][1])
		}
	}
	p, err := f.svc.Playback(ctx, songs[1].EpisodeID)
	if err != nil {
		t.Fatal(err)
	}
	if !near(p.Opening, at[1][0]) || !near(p.Ending, at[1][1]) {
		t.Fatalf("playback: opening %+v, ending %+v", p.Opening, p.Ending)
	}

	// The admin is told why an episode has none yet, and whether an
	// analysis is coming to look.
	from := func(i int) SongSource {
		t.Helper()
		songs, err := f.svc.WorkSongs(ctx, workID)
		if err != nil {
			t.Fatal(err)
		}
		return songs[i].OpeningFrom
	}
	if _, err := f.db.Exec(`UPDATE episode_songs SET pending = 1 WHERE episode_id = ?`, songs[0].EpisodeID); err != nil {
		t.Fatal(err)
	}
	if got := from(0); got != SongLater {
		t.Errorf("pending with no analysis queued: %s", got)
	}
	if err := f.svc.EnqueueAnalysis(ctx, workID); err != nil {
		t.Fatal(err)
	}
	if got := from(0); got != SongWaiting {
		t.Errorf("pending with an analysis queued: %s", got)
	}
	// Sound that could not be read is stored as empty as none at all.
	if _, err := f.db.Exec(`UPDATE episode_songs SET head = x'', tail = x'', opening_start = NULL, opening_end = NULL,
		ending_start = NULL, ending_end = NULL WHERE episode_id = ?`, songs[1].EpisodeID); err != nil {
		t.Fatal(err)
	}
	if got := from(1); got != SongUnreadable {
		t.Errorf("sound not read: %s", got)
	}
	ep, err := f.svc.episodeFile(ctx, songs[2].EpisodeID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ep.video); err != nil {
		t.Fatal(err)
	}
	if got := from(2); got != SongMissing {
		t.Errorf("file gone: %s", got)
	}
}

// TestOpeningSharedWithOne: what an episode's start shares with only one
// other, music under both cold opens or a recap of the last one, is not
// skipped without asking, nor taken over the opening most share.
func TestOpeningSharedWithOne(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(13, 14))}
	op, bgm, cold := s.song(30), s.song(40), s.song(45)
	eps := []printedEpisode{
		// No opening; its cold open has the same music as the next one's.
		{id: 1, head: fingerprint(bgm, s.talk(60))},
		{id: 2, head: fingerprint(bgm, s.talk(10), op, s.talk(20))},
		{id: 3, head: fingerprint(s.talk(20), op, s.talk(50))},
		{id: 4, head: fingerprint(s.talk(15), op, s.talk(55))},
		{id: 5, head: fingerprint(cold, s.talk(5), op, s.talk(20))},
		// Opens with a recap of the last episode's cold open, longer than the opening.
		{id: 6, head: fingerprint(cold, s.talk(5), op, s.talk(20))},
	}
	found := findAll(t, eps)
	near := func(got *Span, start, end float64) bool {
		return got != nil && math.Abs(got.Start-start) <= 0.5 && math.Abs(got.End-end) <= 0.5
	}
	if found[0].openingAuto {
		t.Errorf("episode 1's cold open is skipped without asking: %+v", found[0])
	}
	for i, start := range map[int]float64{1: 50, 2: 20, 3: 15, 4: 50, 5: 50} {
		if f := found[i]; !near(f.opening, start, start+30) || !f.openingAuto {
			t.Errorf("episode %d opening: %+v auto %v shared %d, want %v", i+1, f.opening, f.openingAuto, f.openingShared, start)
		}
	}

	// Two episodes alone: what they share is not known to be the opening.
	two := findAll(t, eps[:2])
	for i, f := range two {
		if f.openingAuto {
			t.Errorf("of two, episode %d is skipped without asking: %+v", i+1, f)
		}
	}
}

// TestOpeningAndASceneShared: two episodes also share the scene after the
// opening (one's recap replays the other's first scene). Their openings
// still end where the song does.
func TestOpeningAndASceneShared(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(1, 2))}
	op, scene := s.song(90), s.song(15)
	var eps []printedEpisode
	for i := range 7 {
		head := fingerprint(s.talk(20), op, s.talk(75))
		if i == 2 || i == 3 {
			head = fingerprint(s.talk(20), op, scene, s.talk(60))
		}
		eps = append(eps, printedEpisode{id: int64(i + 1), head: head, tail: fingerprint(s.talk(30)), tailStart: 1000})
	}
	for i, f := range findAll(t, eps) {
		if f.opening == nil || math.Abs(f.opening.Start-20) > 0.5 || math.Abs(f.opening.End-110) > 0.5 || !f.openingAuto {
			t.Errorf("episode %d opening %+v auto %v, want 20–110 auto", i+1, f.opening, f.openingAuto)
		}
	}
}

// TestTwoOpenings: the opening changes halfway, to a shorter one after a
// long cold open. Both are skipped without asking.
func TestTwoOpenings(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(5, 9))}
	op1, op2 := s.song(90), s.song(70)
	var eps []printedEpisode
	for i := range 12 {
		head := fingerprint(s.talk(20), op1, s.talk(60))
		if i >= 6 {
			head = fingerprint(s.talk(150), op2, s.talk(20))
		}
		eps = append(eps, printedEpisode{id: int64(i + 1), head: head, tail: fingerprint(s.talk(30)), tailStart: 1000})
	}
	for i, f := range findAll(t, eps) {
		start, end := 20.0, 110.0
		if i >= 6 {
			start, end = 150, 220
		}
		if f.opening == nil || math.Abs(f.opening.Start-start) > 0.5 || math.Abs(f.opening.End-end) > 0.5 || !f.openingAuto {
			t.Errorf("episode %d opening %+v auto %v, want %v–%v auto", i+1, f.opening, f.openingAuto, start, end)
		}
	}
}

// An opening cut off where the stretch heard ends, after a long cold open,
// is offered but not skipped without asking: its end is not known.
func TestOpeningCutOffNotAuto(t *testing.T) {
	t.Parallel()
	s := sound{rand.New(rand.NewPCG(7, 8))}
	op := s.song(30)
	cut := op[:len(op)*2/3]
	const tailStart = 1200
	var eps []printedEpisode
	for i := range 4 {
		eps = append(eps, printedEpisode{id: int64(i + 1), head: fingerprint(s.talk(40), cut),
			tail: fingerprint(s.talk(45)), tailStart: tailStart})
	}
	for i, f := range findAll(t, eps) {
		if f.opening == nil {
			t.Fatalf("episode %d: no opening", i+1)
		}
		if f.openingAuto {
			t.Errorf("episode %d: opening %+v cut off at the end of what was heard skipped without asking", i+1, f.opening)
		}
	}
}

// TestCutShortKept finds the songs of the last episode again, those far
// from it unread as matchSongs leaves them: an opening cut off at the end
// of what was heard is still not skipped without asking.
func TestCutShortKept(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(13, 14))}
	op, ed := s.song(30), s.song(30)
	var eps []printedEpisode
	for i := range 8 {
		eps = append(eps, printedEpisode{id: int64(i + 1), head: fingerprint(s.talk(30), op),
			tail: fingerprint(s.talk(10), ed, s.talk(20)), tailStart: 1000})
	}
	all := findAll(t, eps)
	for i, f := range all {
		if f.opening == nil || f.openingAuto {
			t.Fatalf("episode %d: %+v auto %v, want a cut-off opening not skipped", i+1, f.opening, f.openingAuto)
		}
	}
	found := slices.Clone(all)
	redo := make([]bool, len(eps))
	redo[7] = true
	for i := range eps {
		if !nearAny(redo, i) {
			eps[i].head, eps[i].tail = nil, nil
		}
	}
	if err := findSongs(t.Context(), eps, found, redo); err != nil {
		t.Fatal(err)
	}
	for i := range found {
		if found[i].openingAuto {
			t.Errorf("episode %d: skipped without asking once another was found again", i+1)
		}
	}
}

// TestFinaleOpeningIsNotItsEnding gives a finale that plays the opening song
// over its climax and then an ending song no other episode has: the opening
// song is not its ending.
func TestFinaleOpeningIsNotItsEnding(t *testing.T) {
	t.Parallel() // pure computation, and slow under the race detector
	s := sound{rand.New(rand.NewPCG(15, 16))}
	op, ed, last := s.song(30), s.song(30), s.song(90)
	var eps []printedEpisode
	for i := range 4 {
		eps = append(eps, printedEpisode{id: int64(i + 1), head: fingerprint(s.talk(10), op, s.talk(30)),
			tail: fingerprint(s.talk(20), ed, s.talk(20)), tailStart: 1000})
	}
	eps = append(eps, printedEpisode{id: 5, head: fingerprint(s.talk(10), op, s.talk(30)),
		tail: fingerprint(s.talk(40), op, last, s.talk(10)), tailStart: 1000})
	found := findAll(t, eps)
	if found[4].ending != nil {
		t.Errorf("the finale's ending: %+v, want none", found[4].ending)
	}
	if found[0].ending == nil {
		t.Error("episode 1 lost its ending")
	}
}
