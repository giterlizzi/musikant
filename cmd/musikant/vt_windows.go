//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableVT asks the Windows console to read the escape sequences of the
// screen: the old consoles print them as text otherwise.
func enableVT(f *os.File) error {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return err
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
}
