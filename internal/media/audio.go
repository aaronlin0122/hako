package media

import (
	"context"
	"encoding/binary"
	"strconv"

	"github.com/aaronlin0122/hako/internal/audioprint"
)

// AudioPrint fingerprints length seconds of the audio stream with index
// stream in src, from start seconds after the file's beginning.
func (t *Tools) AudioPrint(ctx context.Context, src string, stream int, start, length float64) ([]uint32, error) {
	out, err := t.run(ctx, t.FFmpeg, "-v", "error", "-ss", ftoa(start), "-t", ftoa(length), "-i", src,
		"-map", "0:"+strconv.Itoa(stream), "-vn", "-sn", "-dn",
		// Raw samples carry no times: sound that starts after the file
		// does (a delayed track) would start the print early by as much.
		// Silence fills from start until the sound comes in.
		"-af", "aresample=async=1:first_pts=0",
		"-ac", "1", "-ar", strconv.Itoa(audioprint.SampleRate), "-f", "s16le", "-")
	if err != nil {
		return nil, err
	}
	samples := make([]int16, len(out)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(out[2*i:]))
	}
	return audioprint.Hashes(samples), nil
}
