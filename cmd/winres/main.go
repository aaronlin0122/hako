// Command winres writes the Windows resources linked into hako.exe: its
// icon, its version, and the manifest that gives it the current look for
// its dialogs and sharp text on high-DPI screens. The release build runs it
// before building hako.exe:
//
//	go run ./cmd/winres -version v1.2.3
//
// which writes cmd/hako/rsrc_windows_amd64.syso, picked up by go build.
package main

import (
	"flag"
	"fmt"
	"image"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/aaronlin0122/hako/internal/brand"
	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

// IconID is the icon's resource ID; hako's dialogs load it by this number.
const iconID = 1

func main() {
	ver := flag.String("version", "v0.0.0", "hako's version, vX.Y.Z")
	out := flag.String("o", "cmd/hako/rsrc_windows_amd64.syso", "the object file to write")
	flag.Parse()
	if err := write(*ver, *out); err != nil {
		log.Fatal(err)
	}
}

func write(ver, out string) error {
	nums, err := parse(ver)
	if err != nil {
		return err
	}
	rs := winres.ResourceSet{}

	var images []image.Image
	for _, size := range []int{16, 20, 24, 32, 40, 48, 64, 256} {
		images = append(images, brand.Mark(size, brand.Ink))
	}
	icon, err := winres.NewIconFromImages(images)
	if err != nil {
		return err
	}
	if err := rs.SetIcon(winres.ID(iconID), icon); err != nil {
		return err
	}

	vi := version.Info{FileVersion: nums, ProductVersion: nums}
	for key, value := range map[string]string{
		version.ProductName:      "hako",
		version.FileDescription:  "hako",
		version.CompanyName:      "hako",
		version.ProductVersion:   ver,
		version.FileVersion:      ver,
		version.OriginalFilename: "hako.exe",
	} {
		if err := vi.Set(0, key, value); err != nil {
			return err
		}
	}
	rs.SetVersionInfo(vi)

	rs.SetManifest(winres.AppManifest{
		Compatibility:       winres.Win10AndAbove,
		ExecutionLevel:      winres.AsInvoker,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
		LongPathAware:       true,
	})

	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := rs.WriteObject(f, winres.ArchAMD64); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// parse turns "v1.2.3" into the four numbers a Windows version has.
func parse(ver string) ([4]uint16, error) {
	var nums [4]uint16
	parts := strings.Split(strings.TrimPrefix(ver, "v"), ".")
	if len(parts) != 3 {
		return nums, fmt.Errorf("version %q is not vX.Y.Z", ver)
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return nums, fmt.Errorf("version %q is not vX.Y.Z", ver)
		}
		nums[i] = uint16(n)
	}
	return nums, nil
}
