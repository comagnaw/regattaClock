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
	work, ok := workRect(src)
	if !ok {
		return
	}
	g, ok := geometry(win)
	if !ok {
		return
	}
	clientHeight := float64(g.client.Bottom - g.client.Top)
	frameHeight := float64(g.vis.Bottom - g.vis.Top)
	off := stackOffset(float64(above), nativeScale(clientHeight, float64(height)), frameHeight-clientHeight,
		slot, frameHeight, float64(work.Bottom-work.Top))
	x := work.Left - (g.vis.Left - g.outer.Left)
	y := work.Top + int32(off) - (g.vis.Top - g.outer.Top)
	procSetWindowPos.Call(win, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

// WorkArea is the largest content size, in Fyne units, a window can have on
// the monitor ref is on: its work area (the monitor less the taskbar) less a
// frame like ref's. height is ref's content height in Fyne units, for the
// pixels-per-unit (DPI) scale. ok is false with no window.
func WorkArea(ref uintptr, height float32) (width, h float32, ok bool) {
	if ref == 0 {
		return 0, 0, false
	}
	work, ok := workRect(ref)
	if !ok {
		return 0, 0, false
	}
	g, ok := geometry(ref)
	if !ok {
		return 0, 0, false
	}
	clientW, clientH := float64(g.client.Right-g.client.Left), float64(g.client.Bottom-g.client.Top)
	frameW, frameH := float64(g.vis.Right-g.vis.Left), float64(g.vis.Bottom-g.vis.Top)
	width, h = fitArea(float64(work.Right-work.Left), float64(work.Bottom-work.Top),
		frameW-clientW, frameH-clientH, nativeScale(clientH, float64(height)))
	return width, h, true
}

// workRect is the work area of the monitor win is on, in pixels.
func workRect(win uintptr) (rect, bool) {
	mon, _, _ := procMonitorFromWindow.Call(win, monitorDefaultToNearest)
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return rect{}, false
	}
	return mi.Work, true
}

// winGeometry is a window's rect, its visible frame and its client area.
type winGeometry struct{ outer, vis, client rect }

// geometry reads win's geometry. The visible frame: Windows 10 and later pad
// the window rect with an invisible resize border, which would leave gaps
// between stacked windows.
func geometry(win uintptr) (winGeometry, bool) {
	var g winGeometry
	if ok, _, _ := procGetWindowRect.Call(win, uintptr(unsafe.Pointer(&g.outer))); ok == 0 {
		return g, false
	}
	if ok, _, _ := procGetClientRect.Call(win, uintptr(unsafe.Pointer(&g.client))); ok == 0 {
		return g, false
	}
	g.vis = g.outer
	if procDwmGetWindowAttribute.Find() == nil {
		if hr, _, _ := procDwmGetWindowAttribute.Call(win, dwmwaExtendedFrameBounds,
			uintptr(unsafe.Pointer(&g.vis)), unsafe.Sizeof(g.vis)); hr != 0 {
			g.vis = g.outer
		}
	}
	return g, true
}

// Raise brings win to the top of the z-order without activating it, so the
// keyboard stays where it was.
func Raise(win uintptr) {
	if win == 0 {
		return
	}
	procSetWindowPos.Call(win, hwndTop, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}
