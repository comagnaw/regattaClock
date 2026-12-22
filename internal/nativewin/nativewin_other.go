//go:build !darwin && !windows

package nativewin

// Place does nothing on this platform: the window opens where the window
// manager puts it.
func Place(ref, win uintptr) {}

// Raise does nothing on this platform.
func Raise(win uintptr) {}

// WorkArea reports nothing on this platform: ok is false.
func WorkArea(ref uintptr, height float32) (width, h float32, ok bool) { return 0, 0, false }
