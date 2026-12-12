package resources

import (
	"path"
	"strings"
)

// imageTypes are the pictures every browser draws. SVG is left out: shown
// from hako's own origin, it could run script.
var imageTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
}

// ImageType is the content type of a file named name when the page can show
// it as a picture, or "".
func ImageType(name string) string {
	return imageTypes[strings.ToLower(path.Ext(name))]
}
