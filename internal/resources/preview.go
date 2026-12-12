package resources

import (
	"path"
	"strings"
)

// Preview is how the page can show a file: as a picture, as text, played,
// or not at all (it is only downloaded).
type Preview string

const (
	PreviewNone  Preview = "none"
	PreviewImage Preview = "image"
	PreviewText  Preview = "text"
	PreviewAudio Preview = "audio"
)

type previewType struct {
	preview     Preview
	contentType string
}

// previews are the pictures every browser draws, the plain text people
// share and the music browsers play (not APE, WMA or DSD). SVG and HTML
// are left out: shown from hako's own origin, they could run script. Text
// goes out with no charset, as old Chinese text files are often Big5: the
// page works out the encoding itself.
var previews = map[string]previewType{
	".jpg":  {PreviewImage, "image/jpeg"},
	".jpeg": {PreviewImage, "image/jpeg"},
	".png":  {PreviewImage, "image/png"},
	".gif":  {PreviewImage, "image/gif"},
	".webp": {PreviewImage, "image/webp"},
	".avif": {PreviewImage, "image/avif"},
	".txt":  {PreviewText, "text/plain"},
	".md":   {PreviewText, "text/plain"},
	".nfo":  {PreviewText, "text/plain"},
	".log":  {PreviewText, "text/plain"},
	".cue":  {PreviewText, "text/plain"},
	".srt":  {PreviewText, "text/plain"},
	".ass":  {PreviewText, "text/plain"},
	".ssa":  {PreviewText, "text/plain"},
	".vtt":  {PreviewText, "text/plain"},
	".mp3":  {PreviewAudio, "audio/mpeg"},
	".m4a":  {PreviewAudio, "audio/mp4"},
	".aac":  {PreviewAudio, "audio/aac"},
	".flac": {PreviewAudio, "audio/flac"},
	".ogg":  {PreviewAudio, "audio/ogg"},
	".opus": {PreviewAudio, "audio/ogg"},
	".wav":  {PreviewAudio, "audio/wav"},
}

// PreviewOf says how the page can show a file named name, and the content
// type it is sent with for that; PreviewNone and "" for any other file.
func PreviewOf(name string) (Preview, string) {
	if p, ok := previews[strings.ToLower(path.Ext(name))]; ok {
		return p.preview, p.contentType
	}
	return PreviewNone, ""
}
