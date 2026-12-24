package main

import (
	"os"
	"syscall"
)

var setConsoleMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

// showsColors reports whether a file is a terminal, and tells older ones to show colours.
func showsColors(f *os.File) bool {
	var mode uint32
	if syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) != nil {
		return false
	}
	const colors = 0x0004 // ENABLE_VIRTUAL_TERMINAL_PROCESSING
	ok, _, _ := setConsoleMode.Call(f.Fd(), uintptr(mode|colors))
	return ok != 0
}
