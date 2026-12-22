package regatta

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/nativewin"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Streamer's overlay windows (docs/features/personas/streamer-overlays.md)
// each draw a whole broadcast layout on a window the shape of the OBS canvas,
// so OBS captures one window per scene with Fit to screen and no crop. Every
// part has a spot on a 1920x1080 design canvas, in canvas pixels, and a text
// size in canvas pixels; the window draws that canvas scaled by k window
// units per canvas pixel, text sizes included.

// The design canvas: the OBS canvas, 1920x1080.
const (
	canvasWidth  = float32(1920)
	canvasHeight = float32(1080)
)

// The graphics-safe area (EBU R 95, OBS's Safe Areas guide): 5 % in from
// each edge. A broadcast may crop anything outside it - a TV's overscan, a
// player filling another aspect, a mobile player's controls - so every
// overlay part stays inside.
const (
	safeLeft   = canvasWidth * 0.05 // 96
	safeTop    = canvasHeight * 0.05
	safeRight  = canvasWidth - safeLeft
	safeBottom = canvasHeight - safeTop // 1026
)

// overlayAnchor says which point of a part its canvas position (x, y) names.
type overlayAnchor int

const (
	anchorTopRight     overlayAnchor = iota // the part's top-right corner
	anchorBottomLeft                        // its bottom-left corner
	anchorBottomCentre                      // the middle of its bottom edge
	anchorTopCentre                         // the middle of its top edge
)

// overlayPart is one part of an overlay and its spot on the design canvas.
type overlayPart struct {
	obj    fyne.CanvasObject
	anchor overlayAnchor
	x, y   float32   // canvas pixels
	fixed  fyne.Size // window units; zero: the part's own MinSize, so it follows its text
}

func (p *overlayPart) size() fyne.Size {
	if p.fixed.IsZero() {
		return p.obj.MinSize()
	}
	return p.fixed
}

// place is the part's position and size in a window drawn at k window units
// per canvas pixel.
func (p *overlayPart) place(k float32) (fyne.Position, fyne.Size) {
	s := p.size()
	x, y := p.x*k, p.y*k
	switch p.anchor {
	case anchorTopRight:
		return fyne.NewPos(x-s.Width, y), s
	case anchorBottomLeft:
		return fyne.NewPos(x, y-s.Height), s
	case anchorTopCentre:
		return fyne.NewPos(x-s.Width/2, y), s
	default:
		return fyne.NewPos(x-s.Width/2, y-s.Height), s
	}
}

// canvasBox is the part's box on the design canvas, in canvas pixels:
// left, top, right, bottom.
func (p *overlayPart) canvasBox(k float32) (left, top, right, bottom float32) {
	pos, s := p.place(k)
	return pos.X / k, pos.Y / k, (pos.X + s.Width) / k, (pos.Y + s.Height) / k
}

// overlayLayout lays its parts out at their canvas spots, scaled by k. Its
// container holds exactly the parts' objects.
type overlayLayout struct {
	k     float32
	parts []*overlayPart
}

func (l *overlayLayout) Layout(_ []fyne.CanvasObject, _ fyne.Size) {
	for _, p := range l.parts {
		pos, s := p.place(l.k)
		p.obj.Resize(s)
		p.obj.Move(pos)
	}
}

func (l *overlayLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return overlayWindowSize(l.k)
}

// overlayStage is an overlay's content: its parts, laid out by an
// overlayLayout, and - on every overlay but the Title Overlay - a title bar
// along the bottom of the safe area.
type overlayStage struct {
	layout   *overlayLayout
	stage    *fyne.Container
	title    *canvas.Text // nil without a title bar
	titleBar *overlayPart
}

// titleBarSize - the title bar's text size, in canvas pixels.
const titleBarSize = float32(48)

// newOverlayStage is an empty overlay at scale k, with a title bar if
// titled.
func newOverlayStage(k float32, titled bool) *overlayStage {
	o := &overlayStage{layout: &overlayLayout{k: k}, stage: container.NewWithoutLayout()}
	o.stage.Layout = o.layout
	if titled {
		o.title = text.OverlayLineCenter(common.EmptyString, titleBarSize*k)
		o.title.Color = uitheme.White
		o.titleBar = o.add(&overlayPart{obj: o.title, anchor: anchorBottomCentre, x: canvasWidth / 2, y: safeBottom})
	}
	return o
}

// add puts a part on the overlay.
func (o *overlayStage) add(p *overlayPart) *overlayPart {
	o.layout.parts = append(o.layout.parts, p)
	o.stage.Add(p.obj)
	return p
}

// setTitle writes the title bar, at its own size or, for a title too long
// for the graphics-safe width, smaller until it fits.
func (o *overlayStage) setTitle(t string) {
	o.title.Text = t
	o.title.TextSize = o.fit(t, titleBarSize)
}

// fit is a text size in canvas pixels scaled to the overlay, or smaller if
// t would not fit the graphics-safe width at it.
func (o *overlayStage) fit(t string, size float32) float32 {
	return fitTextSize(t, size*o.layout.k, (safeRight-safeLeft)*o.layout.k, fyne.TextStyle{Bold: true})
}

// overlayWindowSize is an overlay window's content size at scale k.
func overlayWindowSize(k float32) fyne.Size {
	return fyne.NewSize(canvasWidth*k, canvasHeight*k)
}

// overlayScaleFor is the window units per canvas pixel an overlay is drawn
// at: one canvas pixel to one screen pixel (1/pxPerUnit), so OBS captures the
// canvas at 1:1, unless that does not fit the work area (workW x workH, Fyne
// units); then the largest 16:9 that does. A zero work area is unknown and
// no limit.
func overlayScaleFor(pxPerUnit, workW, workH float32) float32 {
	k := float32(1)
	if pxPerUnit > 0 {
		k = 1 / pxPerUnit
	}
	if workW > 0 && workH > 0 {
		k = min(k, workW/canvasWidth, workH/canvasHeight)
	}
	return k
}

// overlayScale is overlayScaleFor on the race tree's monitor.
func (r *Regatta) overlayScale() float32 {
	w, h, _ := nativewin.WorkArea(nativeHandle(r.window), r.window.Canvas().Size().Height)
	return overlayScaleFor(r.window.Canvas().Scale(), w, h)
}

// fitTextSize is size, or for text wider than width at size, the size at
// which it fits. Width is not quite proportional to size (hinting rounds a
// small size), so it re-measures, stepping down at least 2 % each time.
func fitTextSize(t string, size, width float32, style fyne.TextStyle) float32 {
	for range 20 {
		w := fyne.MeasureText(t, size, style).Width
		if w <= width {
			break
		}
		size *= min(width/w, 0.98)
	}
	return size
}

// titleParts is the non-empty of parts, trimmed: the title page's lines.
func titleParts(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != common.EmptyString {
			out = append(out, p)
		}
	}
	return out
}

// titleBarText is the title bar's text: the title's parts joined by " - ",
// skipping an empty one - "VASRA - VSRC Day 2 Regatta - May 9th, 2026".
func titleBarText(parts ...string) string {
	return strings.Join(titleParts(parts...), common.OverlayTitleSeparator)
}

// overlayDate is the regatta's date as a broadcast writes it, "May 9th,
// 2026"; text that is not a recognisable date is kept as printed.
func overlayDate(s string) string {
	d, ok := store.ParseRegattaDate(s)
	if !ok {
		return strings.TrimSpace(s)
	}
	return fmt.Sprintf(common.OverlayDateFormat, d.Month(), d.Day(), ordinalSuffix(d.Day()), d.Year())
}

// ordinalSuffix is "st", "nd", "rd" or "th" for a day of the month.
func ordinalSuffix(day int) string {
	if day%100 >= 11 && day%100 <= 13 {
		return "th"
	}
	switch day % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}
