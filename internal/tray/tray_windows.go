//go:build windows

package tray

import (
	"bytes"
	"encoding/binary"
	"encoding/json"

	"image/color"
	"image/png"
	"net/http"
	"time"

	"fyne.io/systray"
	"github.com/aaronlin0122/hako/internal/brand"
	"golang.org/x/sys/windows"
)

// Run shows the tray icon until the user picks 結束.
func Run(baseURL string) error {
	systray.Run(func() { onReady(baseURL) }, func() {})
	return nil
}

func onReady(baseURL string) {
	running, stopped := icon(brand.Ink), icon(brand.Stopped)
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

// icon wraps hako's mark, 32×32 in c, as an .ico file (ICO files may hold
// a PNG since Windows Vista).
func icon(c color.RGBA) []byte {
	const size = 32
	img := brand.Mark(size, c)
	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, img)
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, 1}) // reserved, type=icon, count
	ico.Write([]byte{size, size, 0, 0})                        // width, height, colours, reserved
	binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})   // planes, bits per pixel
	binary.Write(&ico, binary.LittleEndian, []uint32{uint32(pngBuf.Len()), 6 + 16})
	ico.Write(pngBuf.Bytes())
	return ico.Bytes()
}
