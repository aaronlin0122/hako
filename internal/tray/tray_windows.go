//go:build windows

package tray

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
)

// Run shows the tray icon until the user picks 結束.
func Run(baseURL string) error {
	systray.Run(func() { onReady(baseURL) }, func() {})
	return nil
}

func onReady(baseURL string) {
	running, stopped := icon(color.RGBA{0x2F, 0x2E, 0x2B, 0xFF}), icon(color.RGBA{0xB4, 0x53, 0x2A, 0xFF})
	systray.SetIcon(stopped)
	systray.SetTooltip("hako")

	status := systray.AddMenuItem("檢查中…", "")
	status.Disable()
	systray.AddSeparator()
	open := systray.AddMenuItem("打開 hako", "在瀏覽器打開網站")
	admin := systray.AddMenuItem("打開後台", "")
	systray.AddSeparator()
	quit := systray.AddMenuItem("結束圖示", "只關閉這個圖示，網站繼續運作")

	client := &http.Client{Timeout: 3 * time.Second}
	refresh := func() {
		version, err := fetchVersion(client, baseURL)
		if err != nil {
			systray.SetIcon(stopped)
			systray.SetTooltip("hako：沒有在執行")
			status.SetTitle("hako 沒有在執行")
			return
		}
		systray.SetIcon(running)
		systray.SetTooltip("hako " + version + "：執行中")
		status.SetTitle("執行中 · " + version)
	}
	refresh()

	go func() {
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				refresh()
			case <-open.ClickedCh:
				openBrowser(baseURL + "/")
			case <-admin.ClickedCh:
				openBrowser(baseURL + "/admin")
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func fetchVersion(client *http.Client, baseURL string) (string, error) {
	resp, err := client.Get(baseURL + "/api/system/status")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	return body.Version, nil
}

func openBrowser(url string) {
	verb, _ := windows.UTF16PtrFromString("open")
	target, _ := windows.UTF16PtrFromString(url)
	windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// icon draws a 32×32 rounded square in c and wraps it as an .ico file (ICO
// files may hold a PNG since Windows Vista).
func icon(c color.RGBA) []byte {
	const size, radius = 32, 7
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	inCorner := func(x, y, cx, cy int) bool {
		dx, dy := x-cx, y-cy
		return dx*dx+dy*dy > radius*radius
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			switch {
			case x < radius && y < radius && inCorner(x, y, radius, radius),
				x >= size-radius && y < radius && inCorner(x, y, size-radius-1, radius),
				x < radius && y >= size-radius && inCorner(x, y, radius, size-radius-1),
				x >= size-radius && y >= size-radius && inCorner(x, y, size-radius-1, size-radius-1):
				continue
			}
			img.Set(x, y, c)
		}
	}
	// A white "h": a stem and an arch.
	white := color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	for y := 8; y < 25; y++ {
		for x := 10; x < 13; x++ {
			img.Set(x, y, white)
		}
	}
	for y := 15; y < 18; y++ {
		for x := 13; x < 21; x++ {
			img.Set(x, y, white)
		}
	}
	for y := 17; y < 25; y++ {
		for x := 19; x < 22; x++ {
			img.Set(x, y, white)
		}
	}

	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, img)
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, 1}) // reserved, type=icon, count
	ico.Write([]byte{size, size, 0, 0})                         // width, height, colours, reserved
	binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})   // planes, bits per pixel
	binary.Write(&ico, binary.LittleEndian, []uint32{uint32(pngBuf.Len()), 6 + 16})
	ico.Write(pngBuf.Bytes())
	return ico.Bytes()
}
