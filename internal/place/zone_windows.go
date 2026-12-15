package place

import "os"

// MarkFromInternet tags the file at path as downloaded from the internet,
// as a browser does: opened from Explorer, a program asks first and Office
// keeps a document's macros off. Drives with no room for the tag (FAT,
// exFAT, some NAS shares) leave it untagged.
func MarkFromInternet(path string) {
	_ = os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
}
