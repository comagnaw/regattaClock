//go:build darwin

package nativewin

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <stdint.h>
#import <Cocoa/Cocoa.h>

typedef struct {
	double workX, workTop, workWidth, workHeight;
	double frameWidth, frameHeight, contentWidth, contentHeight;
	int ok;
} rcGeometry;

// rcGetGeometry reads the visible frame (work area) of the screen ref is on
// (else win's, else the main screen) and win's frame and content heights, in
// points. Cocoa's y axis points up, so workTop is the work area's top edge.
static rcGeometry rcGetGeometry(uintptr_t ref, uintptr_t win) {
	rcGeometry g = {0};
	NSWindow *w = (NSWindow *)win;
	NSScreen *screen = ref ? [(NSWindow *)ref screen] : nil;
	if (!screen) screen = [w screen];
	if (!screen) screen = [NSScreen mainScreen];
	if (!screen) return g;
	NSRect vis = [screen visibleFrame];
	NSRect frame = [w frame];
	NSRect content = [w contentRectForFrameRect:frame];
	g.workX = NSMinX(vis);
	g.workTop = NSMaxY(vis);
	g.workWidth = vis.size.width;
	g.workHeight = vis.size.height;
	g.frameWidth = frame.size.width;
	g.frameHeight = frame.size.height;
	g.contentWidth = content.size.width;
	g.contentHeight = content.size.height;
	g.ok = 1;
	return g;
}

static void rcSetTopLeft(uintptr_t win, double x, double top) {
	[(NSWindow *)win setFrameTopLeftPoint:NSMakePoint(x, top)];
}

static void rcRaise(uintptr_t win) {
	[(NSWindow *)win orderFront:nil];
}
*/
import "C"

// Stack moves win so its frame's top-left corner sits at the left edge of the
// work area (below the menu bar, beside the Dock) of the screen ref is on,
// slot frames down: see stackOffset. above is the content height, in Fyne
// units, of the windows stacked above it; height is win's own content height
// in Fyne units, for the points-per-unit scale. Call on the main thread.
func Stack(ref, win uintptr, above, height float32, slot int) {
	if win == 0 {
		return
	}
	g := C.rcGetGeometry(C.uintptr_t(ref), C.uintptr_t(win))
	if g.ok == 0 {
		return
	}
	scale := nativeScale(float64(g.contentHeight), float64(height))
	chrome := float64(g.frameHeight - g.contentHeight)
	off := stackOffset(float64(above), scale, chrome, slot, float64(g.frameHeight), float64(g.workHeight))
	C.rcSetTopLeft(C.uintptr_t(win), g.workX, C.double(float64(g.workTop)-off))
}

// Raise orders win to the front without making it the key window, so the
// keyboard stays where it was. Call on the main thread.
func Raise(win uintptr) {
	if win == 0 {
		return
	}
	C.rcRaise(C.uintptr_t(win))
}

// WorkArea is the largest content size, in Fyne units, a window can have on
// the screen ref is on: its visible frame (below the menu bar, beside the
// Dock) less a frame like ref's. height is ref's content height in Fyne
// units, for the points-per-unit scale. ok is false with no window. Call on
// the main thread.
func WorkArea(ref uintptr, height float32) (width, h float32, ok bool) {
	if ref == 0 {
		return 0, 0, false
	}
	g := C.rcGetGeometry(C.uintptr_t(ref), C.uintptr_t(ref))
	if g.ok == 0 {
		return 0, 0, false
	}
	width, h = fitArea(float64(g.workWidth), float64(g.workHeight),
		float64(g.frameWidth-g.contentWidth), float64(g.frameHeight-g.contentHeight),
		nativeScale(float64(g.contentHeight), float64(height)))
	return width, h, true
}
