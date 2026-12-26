package main

import (
	"syscall"
	"unsafe"
)

// leaveConsole closes the console that Windows opens for a program started from the desktop. A console that was there
// before, such as a terminal, also belongs to another program and stays.
func leaveConsole() {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	var owners [2]uint32
	n, _, _ := kernel.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&owners[0])), uintptr(len(owners)))
	if n == 1 {
		kernel.NewProc("FreeConsole").Call()
	}
}
