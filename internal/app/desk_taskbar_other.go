//go:build !windows

package app

// keepOverTaskbar keeps a window over the taskbar: on Windows only.
func keepOverTaskbar(hwnd uintptr) bool { return false }

// sinkWindow does nothing off Windows: the window is just not kept on top.
func sinkWindow(hwnd uintptr) {}
