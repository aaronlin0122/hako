package audioprint

import (
	"math"
	"math/rand/v2"
	"testing"
)

// tune makes seconds of a made-up song: chords of notes with overtones
// that change every few tenths of a second, over a beat, as songs are.
func tune(r *rand.Rand, seconds float64) []float64 {
	out := make([]float64, int(seconds*SampleRate))
	for i := 0; i < len(out); {
		n := int((0.2 + r.Float64()*0.4) * SampleRate)
		var notes []float64
		for range 3 {
			notes = append(notes, 110*math.Pow(2, float64(r.IntN(36))/12))
		}
		for k := 0; k < n && i < len(out); k, i = k+1, i+1 {
			t := float64(i) / SampleRate
			for _, f := range notes {
				for h := 1.0; h <= 6 && f*h < SampleRate/2; h++ {
					out[i] += math.Sin(2*math.Pi*f*h*t) / h
				}
			}
			// A drum on every beat: a burst of noise that dies away.
			beat := math.Mod(t, 0.5)
			out[i] += r.NormFloat64() * math.Exp(-beat*30) * 2
		}
	}
	return out
}

// talk makes seconds of sound that is not the song: noise shaped in
// bursts, as speech and sound effects are.
func talk(r *rand.Rand, seconds float64) []float64 {
	out := make([]float64, int(seconds*SampleRate))
	var lp float64
	for i := range out {
		lp += (r.NormFloat64() - lp) * 0.3
		out[i] = lp * (1 + math.Sin(float64(i)/900)) * 2
	}
	return out
}

func pcm(parts ...[]float64) []int16 {
	var out []int16
	for _, p := range parts {
		for _, v := range p {
			out = append(out, int16(max(-32000, min(32000, v*3000))))
		}
	}
	return out
}

func scaled(x []float64, gain float64, noise *rand.Rand, level float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = v*gain + noise.NormFloat64()*level
	}
	return out
}

func TestLongestFindsTheSharedSong(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	song := tune(r, 90)
	// The same song after a different cold open, quieter and under noise,
	// as a second episode's opening is.
	a := Hashes(pcm(talk(r, 60), song, talk(r, 100)))
	b := Hashes(pcm(talk(r, 25), scaled(song, 0.6, r, 0.3), talk(r, 120)))
	m, ok := Longest(a, b, Frames(15))
	if !ok {
		t.Fatal("no match")
	}
	aStart, aEnd := m.SpanA()
	bStart, bEnd := m.SpanB()
	near := func(got, want float64) bool { return math.Abs(got-want) <= 0.4 }
	if !near(aStart, 60) || !near(aEnd, 150) || !near(bStart, 25) || !near(bEnd, 115) {
		t.Fatalf("matched %.2f–%.2fs and %.2f–%.2fs, want 60–150 and 25–115", aStart, aEnd, bStart, bEnd)
	}
}

func TestLongestFindsNothingInUnrelatedSound(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	a := Hashes(pcm(talk(r, 30), tune(r, 90), talk(r, 60)))
	b := Hashes(pcm(talk(r, 50), tune(r, 90), talk(r, 40)))
	if m, ok := Longest(a, b, Frames(15)); ok {
		t.Fatalf("matched unrelated sound: %+v", m)
	}
}

func TestSilenceMatchesNothing(t *testing.T) {
	quiet := make([]float64, 60*SampleRate)
	a := Hashes(pcm(quiet))
	for _, h := range a {
		if h != Quiet {
			t.Fatalf("silence hashed as %x", h)
		}
	}
	if _, ok := Longest(a, a, Frames(15)); ok {
		t.Fatal("silence matched silence")
	}
}
