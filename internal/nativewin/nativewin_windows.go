//go:build windows

package nativewin

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                    = windows.NewLazySystemDLL("user32.dll")
	dwmapi                    = windows.NewLazySystemDLL("dwmapi.dll")
	procMonitorFromWindow     = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW       = user32.NewProc("GetMonitorInfoW")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procGetClientRect         = user32.NewProc("GetClientRect")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
)

const (
	monitorDefaultToNearest  = 2
	dwmwaExtendedFrameBounds = 9
	hwndTop                  = 0
	swpNoSize                = 0x0001
	swpNoMove                = 0x0002
	swpNoZOrder              = 0x0004
	swpNoActivate            = 0x0010
)

type rect struct{ Left, Top, Right, Bottom int32 }

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

// Stack moves win so its visible frame's top-left corner sits at the top-left
// of the work area (the monitor less the taskbar) of the monitor ref is on,
// slot frames down: see stackOffset. above is the content height, in Fyne
// units, of the windows stacked above it; height is win's own content height
// in Fyne units, for the pixels-per-unit (DPI) scale.
func Stack(ref, win uintptr, above, height float32, slot int) {
	if win == 0 {
		return
	}
	src := ref
	if src == 0 {
		src = win
	}
	mon, _, _ := procMonitorFromWindow.Call(src, monitorDefaultToNearest)
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	var outer, client rect
	if ok, _, _ := procGetWindowRect.Call(win, uintptr(unsafe.Pointer(&outer))); ok == 0 {
		return
	}
	if ok, _, _ := procGetClientRect.Call(win, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return
	}
	// The visible frame: Windows 10 and later pad the window rect with an
	// invisible resize border, which would leave gaps between the windows.
	vis := outer
	if procDwmGetWindowAttribute.Find() == nil {
		if hr, _, _ := procDwmGetWindowAttribute.Call(win, dwmwaExtendedFrameBounds,
			uintptr(unsafe.Pointer(&vis)), unsafe.Sizeof(vis)); hr != 0 {
			vis = outer
		}
	}
	clientHeight := float64(client.Bottom - client.Top)
	frameHeight := float64(vis.Bottom - vis.Top)
	off := stackOffset(float64(above), nativeScale(clientHeight, float64(height)), frameHeight-clientHeight,
		slot, frameHeight, float64(mi.Work.Bottom-mi.Work.Top))
	x := mi.Work.Left - (vis.Left - outer.Left)
	y := mi.Work.Top + int32(off) - (vis.Top - outer.Top)
	procSetWindowPos.Call(win, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

// Raise brings win to the top of the z-order without activating it, so the
// keyboard stays where it was.
func Raise(win uintptr) {
	if win == 0 {
		return
	}
	procSetWindowPos.Call(win, hwndTop, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}
