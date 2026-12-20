//go:build !darwin && !windows

package nativewin

// Stack does nothing on this platform: the window opens where the window
// manager puts it.
func Stack(ref, win uintptr, above, height float32, slot int) {}

// Raise does nothing on this platform.
func Raise(win uintptr) {}
