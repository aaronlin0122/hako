//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// attachConsole gives the commands typed in a terminal somewhere to write:
// hako.exe is a windowed program, so that a double-click, the tray icon
// and the installer open no console window, and Windows gives it none.
// An output it was given, a file or the pipe hako reads its own children
// through, is kept: only one that is missing goes to the terminal.
func attachConsole() {
	out, errOut := given(windows.STD_OUTPUT_HANDLE), given(windows.STD_ERROR_HANDLE)
	if out && errOut {
		return
	}
	const attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS, (DWORD)-1
	if ok, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(attachParentProcess & 0xFFFFFFFF); ok == 0 {
		return
	}
	f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	if !out {
		os.Stdout = f
	}
	if !errOut {
		os.Stderr = f
	}
}

// given reports whether the process was started with this standard
// handle set.
func given(std uint32) bool {
	h, err := windows.GetStdHandle(std)
	return err == nil && h != 0 && h != windows.InvalidHandle
}

// init keeps DLLs out of the folder hako.exe runs from, for the libraries
// Windows itself loads later (the dialogs' common controls, COM): a
// downloaded hako asked to run elevated may sit in Downloads beside a DLL
// someone else put there.
func init() {
	_ = windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
}
