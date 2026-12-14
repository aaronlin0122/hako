// Package audioprint turns sound into a fingerprint, one 32-bit hash per
// short frame, and finds the longest stretch two fingerprints share: the
// same song in two episodes, even mixed a little differently or under
// other sounds.
//
// The hash is the one Haitsma and Kalker describe ("A Highly Robust Audio
// Fingerprinting System", 2002): each bit says whether the energy
// difference between two neighbouring frequency bands grew or shrank from
// the frame before. Loudness and the overall tone of the mix cancel out;
// the melody and rhythm stay.
package audioprint

import (
	"math"
	"math/bits"
	"math/cmplx"
)

const (
	// SampleRate is the rate the samples handed to Hashes must have: mono.
	SampleRate = 8000
	frameSize  = 2048 // 256 ms
	hop        = 256  // 32 ms: two copies of a song never line up closer than half this
	bands      = 33
	lowHz      = 300.0
	highHz     = 2000.0
	// quietPower is the mean power per sample, of 16-bit samples, below
	// which a frame is silence. Silence hashes alike everywhere, so it is
	// never taken for shared sound.
	quietPower = 100.0
)

// FrameSeconds is the time between two hashes.
const FrameSeconds = float64(hop) / SampleRate

// Frames is how many hashes cover seconds.
func Frames(seconds float64) int { return int(math.Round(seconds / FrameSeconds)) }

// Seconds is where the hash at frame starts.
func Seconds(frame int) float64 { return float64(frame) * FrameSeconds }

// Quiet is the hash of a silent frame, which matches nothing.
const Quiet uint32 = 0

// Hashes fingerprints mono 16-bit samples at SampleRate: one hash per
// FrameSeconds, the first covering the frame that starts at sample 0.
func Hashes(samples []int16) []uint32 {
	if len(samples) < frameSize {
		return nil
	}
	n := (len(samples)-frameSize)/hop + 1
	edges := bandEdges()
	sp := newSpectrum(edges[bands])
	out := make([]uint32, n)
	prev := make([]float64, bands)
	cur := make([]float64, bands)
	for f := range n {
		power := sp.transform(samples[f*hop : f*hop+frameSize])
		for b := range bands {
			var e float64
			for _, p := range sp.power[edges[b]:edges[b+1]] {
				e += p
			}
			cur[b] = e
		}
		quiet := power < quietPower
		if f > 0 && !quiet {
			var h uint32
			for b := range bands - 1 {
				if cur[b]-cur[b+1]-(prev[b]-prev[b+1]) > 0 {
					h |= 1 << b
				}
			}
			if h == Quiet {
				h = 1 // a real hash of all zeros is rare; keep it from reading as silence
			}
			out[f] = h
		}
		prev, cur = cur, prev
	}
	return out
}

// bandEdges are the FFT bins where each of the bands starts, and where
// the last ends: spaced evenly on a log scale from lowHz to highHz.
func bandEdges() []int {
	edges := make([]int, bands+1)
	for b := range edges {
		hz := lowHz * math.Pow(highHz/lowHz, float64(b)/bands)
		edges[b] = int(math.Round(hz * frameSize / SampleRate))
	}
	return edges
}

// spectrum is the power in the low bins of a windowed frame's Fourier
// transform. A frame is real, so it is transformed as half as many
// complex numbers, the even samples the real parts and the odd ones the
// imaginary parts, and the two halves are pulled apart afterwards: half
// the work of transforming it whole.
type spectrum struct {
	window []float64
	rev    []int        // where each of the half-length input lands, bits reversed
	twist  []complex128 // e^(-2πij/half), the butterflies' factors
	split  []complex128 // e^(-2πik/frameSize) for each bin kept
	z      []complex128
	// power is 4|X[k]|² for each bin k kept: the scale is the same for
	// every bin, and the hash only compares them.
	power []float64
}

const half = frameSize / 2

func newSpectrum(bins int) *spectrum {
	s := &spectrum{
		window: make([]float64, frameSize),
		rev:    make([]int, half),
		twist:  make([]complex128, half/2),
		split:  make([]complex128, bins),
		z:      make([]complex128, half),
		power:  make([]float64, bins),
	}
	for i := range s.window {
		s.window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(frameSize-1))
	}
	shift := bits.UintSize - bits.TrailingZeros(uint(half))
	for i := range s.rev {
		s.rev[i] = int(bits.Reverse(uint(i)) >> shift)
	}
	for j := range s.twist {
		s.twist[j] = cmplx.Rect(1, -2*math.Pi*float64(j)/half)
	}
	for k := range s.split {
		s.split[k] = cmplx.Rect(1, -2*math.Pi*float64(k)/frameSize)
	}
	return s
}

// transform fills power from frame, frameSize samples long, and returns
// the frame's mean power per sample before the window.
func (s *spectrum) transform(frame []int16) float64 {
	var power float64
	for i := range half {
		a, b := float64(frame[2*i]), float64(frame[2*i+1])
		power += a*a + b*b
		s.z[s.rev[i]] = complex(a*s.window[2*i], b*s.window[2*i+1])
	}
	for size := 2; size <= half; size <<= 1 {
		stride := half / size
		for start := 0; start < half; start += size {
			for k := range size / 2 {
				a, b := s.z[start+k], s.z[start+k+size/2]*s.twist[k*stride]
				s.z[start+k], s.z[start+k+size/2] = a+b, a-b
			}
		}
	}
	// Z[k] = E[k] + iO[k], E and O the transforms of the even and odd
	// samples, so 2E[k] = Z[k] + conj(Z[half-k]) and 2iO[k] = Z[k] -
	// conj(Z[half-k]); X[k] = E[k] + e^(-2πik/frameSize)O[k].
	for k := range s.power {
		zk, zm := s.z[k], cmplx.Conj(s.z[(half-k)%half])
		x := zk + zm + s.split[k]*(zk-zm)*complex(0, -1)
		s.power[k] = real(x)*real(x) + imag(x)*imag(x)
	}
	return power / frameSize
}

// Match is a stretch two fingerprints share, in frames.
type Match struct {
	// A and B are where it starts in each.
	A, B int
	// Len is how many frames it lasts.
	Len int
}

// SpanA is the time the match covers in a: from its first frame's start
// to its last frame's end.
func (m Match) SpanA() (start, end float64) {
	return Seconds(m.A), Seconds(m.A+m.Len-1) + float64(frameSize)/SampleRate
}

// SpanB is the time the match covers in b.
func (m Match) SpanB() (start, end float64) {
	return Seconds(m.B), Seconds(m.B+m.Len-1) + float64(frameSize)/SampleRate
}

const (
	// smooth is how many frames, two seconds, are judged together: one
	// frame alone is too noisy to tell shared sound from chance.
	smooth = 64
	// sameBits is the most bits, on average over smooth frames, in which
	// two hashes of the same sound differ. Unrelated sound differs in about
	// half, 16; the same song under other sound in well under that.
	sameBits = 11
	// edgeBits is the most bits in which a single frame at either end of a
	// match may differ, to trim the edges the smoothing blurs.
	edgeBits = 11
	// bridge is the longest stretch, three seconds, that may fail inside a
	// match: a shout or an explosion over the song.
	bridge = 96
	// coarse is the stride of the first search over every shift: one frame
	// in coarse is enough to find where two fingerprints line up.
	coarse = 4
)

// Longest finds the longest stretch of at least minLen frames that a and
// b share. ok is false when there is none.
//
// Every shift of one against the other is tried on every coarse-th frame;
// the best is then measured again frame by frame, at the shifts around it.
func Longest(a, b []uint32, minLen int) (m Match, ok bool) {
	minLen = max(minLen, smooth)
	errs := make([]int, 0, min(len(a), len(b)))
	var pass []bool // longestRun's, kept from one shift to the next
	best, bestShift := 0, 0
	// shift is where b's first frame falls in a.
	for shift := -(len(b) - minLen); shift <= len(a)-minLen; shift++ {
		i0, i1 := max(0, shift), min(len(a), shift+len(b))
		if i1-i0 <= max(minLen, best) {
			continue
		}
		errs = errs[:0]
		for i := i0; i < i1; i += coarse {
			errs = append(errs, distance(a[i], b[i-shift]))
		}
		if _, n := longestRun(errs, smooth/coarse, bridge/coarse, 32, &pass); n*coarse > best {
			best, bestShift = n*coarse, shift
		}
	}
	if best < minLen {
		return Match{}, false
	}
	for shift := bestShift - coarse/2; shift <= bestShift+coarse/2; shift++ {
		i0, i1 := max(0, shift), min(len(a), shift+len(b))
		if i1 <= i0 {
			continue
		}
		errs = errs[:0]
		for i := i0; i < i1; i++ {
			errs = append(errs, distance(a[i], b[i-shift]))
		}
		if start, n := longestRun(errs, smooth, bridge, edgeBits, &pass); n >= minLen && n > m.Len {
			m, ok = Match{A: i0 + start, B: i0 + start - shift, Len: n}, true
		}
	}
	return m, ok
}

func distance(x, y uint32) int {
	if x == Quiet || y == Quiet {
		return 32
	}
	return bits.OnesCount32(x ^ y)
}

// longestRun finds the longest stretch of errs whose windows of width
// values average at most sameBits, bridging failing stretches of up to
// gap values (a loud sound over the song), trimmed at both ends to values
// of at most edge. room is memory it reuses from one call to the next.
func longestRun(errs []int, width, gap, edge int, room *[]bool) (start, n int) {
	if len(errs) < width {
		return 0, 0
	}
	windows := len(errs) - width + 1
	if cap(*room) < windows {
		*room = make([]bool, windows)
	}
	pass := (*room)[:windows]
	sum := 0
	for _, e := range errs[:width] {
		sum += e
	}
	for w := range windows {
		if w > 0 {
			sum += errs[w+width-1] - errs[w-1]
		}
		pass[w] = sum <= width*sameBits
	}
	last := -1 // the last passing window
	for w := range windows {
		if !pass[w] {
			continue
		}
		if last >= 0 && w-last-1 <= gap {
			for k := last + 1; k < w; k++ {
				pass[k] = true
			}
		}
		last = w
	}
	for w := 0; w < windows; {
		if !pass[w] {
			w++
			continue
		}
		first := w
		for w < windows && pass[w] {
			w++
		}
		// Windows first..w-1 pass: values first..w+width-2 are covered.
		s, e := first, w+width-2
		for s <= e && !settled(errs[s:min(e+1, s+settle)], errs[s], edge) {
			s++
		}
		for e >= s && !settled(errs[max(s, e+1-settle):e+1], errs[e], edge) {
			e--
		}
		if e-s+1 > n {
			start, n = s, e-s+1
		}
	}
	return start, n
}

// settle is how many values, a quarter of a second, must agree where a
// match is trimmed to start or end: one frame of other sound can differ
// little by chance.
const settle = 8

// settled reports whether the values at the edge of a match look like the
// match: the nearest at most edge, and all of them sameBits on average.
func settled(vals []int, nearest, edge int) bool {
	if nearest > edge {
		return false
	}
	sum := 0
	for _, v := range vals {
		sum += v
	}
	return sum <= len(vals)*sameBits
}
