//go:build windows

package setup

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The dialogs are Windows task dialogs (TaskDialogIndirect, in Common
// Controls 6, which hako.exe's manifest asks for).
var (
	comctl32               = windows.NewLazySystemDLL("comctl32.dll")
	procTaskDialogIndirect = comctl32.NewProc("TaskDialogIndirect")
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procSendMessage        = user32.NewProc("SendMessageW")
)

const (
	tdfAllowCancel    = 0x0008
	tdfExpandFooter   = 0x0040
	tdfVerifyChecked  = 0x0100
	tdfProgressBar    = 0x0200
	tdfCallbackTimer  = 0x0800
	tdfSizeToContent  = 0x01000000
	tdcbfClose        = 0x0020
	idClose           = 8
	wmUser            = 0x0400
	tdmClickButton    = wmUser + 102
	tdmSetProgressPos = wmUser + 106
	tdmSetElementText = wmUser + 108
	tdmEnableButton   = wmUser + 111
	tdmSetShield      = wmUser + 115
	tdnCreated        = 0
	tdnButtonClicked  = 2
	tdnTimer          = 4
	tdeContent        = 0
)

// Icons a dialog can show: hako's own (its resource ID in hako.exe) or one
// of Windows'.
const (
	iconHako    = 1
	iconWarning = 0xFFFF // TD_WARNING_ICON
	iconError   = 0xFFFE // TD_ERROR_ICON
)

// button is one of a dialog's buttons; ids are the caller's, from 100 up.
type button struct {
	id   int
	text string
}

// dialog describes a task dialog. The first button is the default one.
type dialog struct {
	icon        uintptr
	instruction string
	content     string
	details     string // under 詳細資料, folded away
	buttons     []button
	shield      int    // the button that needs administrator rights, if any
	check       string // a checkbox under the content, if any
	cancel      int    // the button Esc and the title bar's ✕ press, if any
	// tick, when set, runs on the dialog's thread about five times a
	// second; the dialog shows a progress bar and no button of its own
	// until tick closes it.
	tick func(l live)
}

// live is an open dialog, for tick to change.
type live struct{ hwnd uintptr }

func (l live) send(msg, w, p uintptr) { procSendMessage.Call(l.hwnd, msg, w, p) }

func (l live) setContent(s string) {
	p, _ := windows.UTF16PtrFromString(s)
	l.send(tdmSetElementText, tdeContent, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p) // only a uintptr reaches the call
}

func (l live) setProgress(percent int) { l.send(tdmSetProgressPos, uintptr(percent), 0) }

// close shuts a progress dialog.
func (l live) close() {
	l.send(tdmEnableButton, idClose, 1)
	l.send(tdmClickButton, idClose, 0)
}

// One dialog is open at a time; the callback finds it here.
var (
	openMu   sync.Mutex
	open     *dialog
	closing  bool
	callback = windows.NewCallback(func(hwnd, msg, wParam, lParam, ref uintptr) uintptr {
		openMu.Lock()
		d, done := open, closing
		openMu.Unlock()
		if d == nil {
			return 0
		}
		l := live{hwnd}
		switch msg {
		case tdnCreated:
			if d.shield != 0 {
				l.send(tdmSetShield, uintptr(d.shield), 1)
			}
			if d.tick != nil {
				l.send(tdmEnableButton, idClose, 0)
			}
		case tdnTimer:
			if d.tick != nil {
				d.tick(l)
			}
		case tdnButtonClicked:
			// A progress dialog closes only when its work is done.
			if d.tick != nil && !done {
				return 1 // S_FALSE
			}
		}
		return 0
	})
)

// show shows d and waits for it to close, returning the button pressed and
// whether the checkbox was ticked.
func show(d dialog) (int, bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := procTaskDialogIndirect.Find(); err != nil {
		return 0, false, err
	}

	var keep [][]uint16 // the strings the config points to, alive until it returns
	str := func(s string) uintptr {
		if s == "" {
			return 0
		}
		u, _ := windows.UTF16FromString(s)
		keep = append(keep, u)
		return uintptr(unsafe.Pointer(&u[0]))
	}
	// TASKDIALOGCONFIG and TASKDIALOG_BUTTON are packed to 1 byte, so they
	// are written out field by field.
	var buttons []byte
	for _, b := range d.buttons {
		buttons = binary.LittleEndian.AppendUint32(buttons, uint32(b.id))
		buttons = binary.LittleEndian.AppendUint64(buttons, uint64(str(b.text)))
	}
	flags := uint32(tdfSizeToContent)
	var common uint32
	if d.cancel != 0 {
		flags |= tdfAllowCancel
	}
	if d.details != "" {
		flags |= tdfExpandFooter
	}
	if d.tick != nil {
		flags |= tdfProgressBar | tdfCallbackTimer
		common = tdcbfClose
	}
	var module windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &module)
	icon := d.icon
	if icon == 0 {
		icon = iconHako
	}

	var c []byte
	u32 := func(v uint32) { c = binary.LittleEndian.AppendUint32(c, v) }
	ptr := func(v uintptr) { c = binary.LittleEndian.AppendUint64(c, uint64(v)) }
	u32(0) // cbSize, set below
	ptr(0) // hwndParent
	ptr(uintptr(module))
	u32(flags)
	u32(common)
	ptr(str("hako"))
	ptr(icon)
	ptr(str(d.instruction))
	ptr(str(d.content))
	u32(uint32(len(d.buttons)))
	if len(buttons) > 0 {
		ptr(uintptr(unsafe.Pointer(&buttons[0])))
	} else {
		ptr(0)
	}
	if len(d.buttons) > 0 {
		u32(uint32(d.buttons[0].id))
	} else {
		u32(0)
	}
	u32(0) // cRadioButtons
	ptr(0) // pRadioButtons
	u32(0) // nDefaultRadioButton
	ptr(str(d.check))
	ptr(str(d.details))
	ptr(str(textHideDetails))
	ptr(str(textShowDetails))
	ptr(0) // footer icon
	ptr(0) // footer
	ptr(callback)
	ptr(0) // lpCallbackData
	u32(0) // cxWidth: as wide as Windows chooses
	binary.LittleEndian.PutUint32(c, uint32(len(c)))

	openMu.Lock()
	open, closing = &d, false
	openMu.Unlock()
	defer func() {
		openMu.Lock()
		open = nil
		openMu.Unlock()
	}()

	var pressed int32
	var checked int32
	hr, _, _ := procTaskDialogIndirect.Call(
		uintptr(unsafe.Pointer(&c[0])),
		uintptr(unsafe.Pointer(&pressed)),
		0,
		uintptr(unsafe.Pointer(&checked)),
	)
	runtime.KeepAlive(keep)
	runtime.KeepAlive(buttons)
	if hr != 0 {
		return 0, false, fmt.Errorf("TaskDialogIndirect: HRESULT %#x", hr)
	}
	return int(pressed), checked != 0, nil
}

// ask shows a question with the buttons given and returns the one pressed
// (cancel's if the dialog was dismissed).
func ask(d dialog) int {
	pressed, _, err := show(d)
	if err != nil {
		return d.cancel
	}
	return pressed
}

// tell shows a message with a single 關閉 button.
func tell(icon uintptr, instruction, content string) {
	_, _, _ = show(dialog{icon: icon, instruction: instruction, content: content,
		buttons: []button{{idCloseButton, textClose}}, cancel: idCloseButton})
}

// fail tells about an error.
func fail(instruction string, err error) {
	tell(iconError, instruction, err.Error())
}

// steps runs work in a progress dialog that lists names and ticks each off
// as work reports reaching the next one, then closes it. It returns
// work's error.
func steps(instruction string, names []string, work func(next func()) error) error {
	var mu sync.Mutex
	at, finished := 0, false
	var result error
	var doneAt time.Time
	go func() {
		err := work(func() {
			mu.Lock()
			at++
			mu.Unlock()
		})
		mu.Lock()
		result, finished, doneAt = err, true, time.Now()
		if err == nil {
			at = len(names)
		}
		mu.Unlock()
	}()

	render := func(at int) string {
		var s string
		for i, n := range names {
			switch {
			case i < at:
				s += "●　" + n
			case i == at:
				s += "○　" + n + "…"
			default:
				s += "○　" + n
			}
			if i < len(names)-1 {
				s += "\n"
			}
		}
		return s
	}
	_, _, err := show(dialog{
		instruction: instruction,
		content:     render(0),
		tick: func(l live) {
			mu.Lock()
			a, f, when := at, finished, doneAt
			mu.Unlock()
			l.setContent(render(a))
			l.setProgress(100 * a / len(names))
			// The last tick stays on screen a moment before it closes.
			if f && time.Since(when) > 600*time.Millisecond {
				openMu.Lock()
				closing = true
				openMu.Unlock()
				l.close()
			}
		},
	})
	if err != nil {
		// No dialog: do the work without one.
		for {
			mu.Lock()
			f := finished
			mu.Unlock()
			if f {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	return result
}
