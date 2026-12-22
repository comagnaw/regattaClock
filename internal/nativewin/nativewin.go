// Package nativewin does the little window management Fyne does not offer:
// placing a window at a set spot on a monitor, bringing it to the front
// without taking keyboard focus, and measuring a monitor's work area. It works on the native handle Fyne hands out
// through driver.NativeWindow (an NSWindow on macOS, an HWND on Windows); on
// any other platform, or with a zero handle (Fyne's test driver), every call
// does nothing.
package nativewin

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
