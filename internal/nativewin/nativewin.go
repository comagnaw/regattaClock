// Package nativewin does the little window management Fyne does not offer:
// placing a window at a set spot on a monitor, bringing it to the front
// without taking keyboard focus, and measuring a monitor's work area. It works on the native handle Fyne hands out
// through driver.NativeWindow (an NSWindow on macOS, an HWND on Windows); on
// any other platform, or with a zero handle (Fyne's test driver), every call
// does nothing.
package nativewin

// stackOffset is how far below the top of a monitor's work area the frame of
// the window in stacking slot slot goes, so that stacked windows' frames
// touch: the content heights of the windows above it (above, in Fyne units,
// times scale native units per Fyne unit) plus one frame chrome (title bar
// and borders, in native units) for each of them. The result is clamped so a
// frame frameHeight tall stays inside a work area workHeight tall, overlapping
// the window above rather than running off the bottom of the screen.
func stackOffset(above, scale, chrome float64, slot int, frameHeight, workHeight float64) float64 {
	off := above*scale + float64(slot)*chrome
	if off+frameHeight > workHeight {
		off = workHeight - frameHeight
	}
	return max(off, 0)
}

// nativeScale is native units per Fyne unit, from a window's content height
// in each; 1 when the Fyne height is unknown.
func nativeScale(native, fyneHeight float64) float64 {
	if fyneHeight <= 0 || native <= 0 {
		return 1
	}
	return native / fyneHeight
}

// fitArea is the largest content size, in Fyne units, a window can have
// inside a work area workW x workH (native units) once its frame adds
// chromeW x chromeH (native units), at scale native units per Fyne unit.
func fitArea(workW, workH, chromeW, chromeH, scale float64) (width, height float32) {
	if scale <= 0 {
		scale = 1
	}
	return float32(max(workW-chromeW, 0) / scale), float32(max(workH-chromeH, 0) / scale)
}
