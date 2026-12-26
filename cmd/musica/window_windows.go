package main

import (
	"os"
	"syscall"
	"unsafe"
)

var consolePrograms = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// ownWindow reports whether Windows opened a window only for this program, as after a double
// click on a file. The window closes with the program, and a mistake could not be read.
func ownWindow() bool {
	var mode uint32
	if syscall.GetConsoleMode(syscall.Handle(os.Stdin.Fd()), &mode) != nil {
		return false
	}
	var ids [2]uint32
	n, _, _ := consolePrograms.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}
