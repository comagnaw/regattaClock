package regatta

import (
	"fmt"
	"math"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

func TestOverlayScaleFor(t *testing.T) {
	cases := []struct {
		name                    string
		pxPerUnit, workW, workH float32
		want                    float32
	}{
		{"100 % with room: 1:1", 1, 1920, 1080, 1},
		{"150 % with room: one canvas pixel per screen pixel", 1.5, 1920, 1080, 1 / 1.5},
		{"a 1080p screen less the taskbar and frame: the largest 16:9 that fits", 1, 1918, 1008, 1008 / canvasHeight},
		{"a narrow work area limits by width", 1, 960, 1000, 0.5},
		{"unknown work area: 1:1", 1.25, 0, 0, 0.8},
		{"unknown scale counts as 1", 0, 0, 0, 1},
	}
	for _, c := range cases {
		if got := overlayScaleFor(c.pxPerUnit, c.workW, c.workH); math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("%s: overlayScaleFor = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestOverlayTitleAndDate(t *testing.T) {
	cases := []struct{ name, date, want string }{
		{"VSRC Day 2 Regatta", "2026-05-09", "VSRC Day 2 Regatta - May 9th, 2026"},
		{"Polar Bear Regatta", "March 1, 2026", "Polar Bear Regatta - March 1st, 2026"},
		{"X", "2026-06-02", "X - June 2nd, 2026"},
		{"X", "2026-06-03", "X - June 3rd, 2026"},
		{"X", "2026-06-11", "X - June 11th, 2026"},
		{"X", "2026-06-12", "X - June 12th, 2026"},
		{"X", "2026-06-13", "X - June 13th, 2026"},
		{"X", "2026-06-22", "X - June 22nd, 2026"},
		{"X", "2026-06-23", "X - June 23rd, 2026"},
		{"X", "the second Saturday", "X - the second Saturday"}, // kept as printed
		{"  Spaced  ", "", "Spaced"},
		{"", "2026-05-09", "May 9th, 2026"},
		{"", "", ""},
	}
	for _, c := range cases {
		if got := titleBarText(c.name, overlayDate(c.date)); got != c.want {
			t.Errorf("titleBarText(%q, overlayDate(%q)) = %q, want %q", c.name, c.date, got, c.want)
		}
	}
}

// laidOutRaceOverlay builds a Race Overlay at scale k with the longest
// content a regatta day is likely to put on it, and lays it out.
func laidOutRaceOverlay(t *testing.T, k float32) *raceOverlay {
	t.Helper()
	test.NewTempApp(t)
	r := &Regatta{schedule: &store.Schedule{}}
	s := &streamer{}
	o := r.newRaceOverlay(s, k)
	s.clockTime.Text = "88:88.8"
	s.clockWinning.Text = fmt.Sprintf(common.OnAirWinningTimeFormat, "88:88.8")
	long := "Thomas Jefferson High School for Science and Technology (EXH · B · Smith, Jones)"
	lines := []string{}
	for lane := 1; lane <= onAirLaneRows; lane++ {
		lines = append(lines, fmt.Sprintf("%d  %s", lane, long))
	}
	o.setLanes(onAirLanesTitleIndent+"#88 23:59 M-JR-1x/2x Petite Final", lines)
	o.setTitle(titleBarText("Virginia Scholastic Rowing Association", "Virginia Scholastic Rowing Championship Day 2 Regatta", overlayDate("2026-09-30")))
	o.layout.Layout(nil, overlayWindowSize(k))
	return o
}

// TestRaceOverlayInsideGraphicsSafe - with the longest likely content,
// every part of the Race Overlay lies inside the graphics-safe area, and no
// two parts overlap: the lanes stay clear of the title bar and the clock.
func TestRaceOverlayInsideGraphicsSafe(t *testing.T) {
	o := laidOutRaceOverlay(t, 1)
	parts := map[string]*overlayPart{"clock": o.clock, "lanes": o.lanes, "title bar": o.titleBar}
	for name, p := range parts {
		l, tp, rt, b := p.canvasBox(1)
		if l < safeLeft || tp < safeTop || rt > safeRight || b > safeBottom {
			t.Errorf("%s box (%v, %v)-(%v, %v) outside graphics safe (%v, %v)-(%v, %v)",
				name, l, tp, rt, b, safeLeft, safeTop, safeRight, safeBottom)
		}
	}
	for a, pa := range parts {
		for b, pb := range parts {
			if a >= b {
				continue
			}
			al, at, ar, ab := pa.canvasBox(1)
			bl, bt, br, bb := pb.canvasBox(1)
			if al < br && bl < ar && at < bb && bt < ab {
				t.Errorf("%s (%v, %v)-(%v, %v) overlaps %s (%v, %v)-(%v, %v)", a, al, at, ar, ab, b, bl, bt, br, bb)
			}
		}
	}
	if _, top, right, _ := o.clock.canvasBox(1); top != safeTop || right != safeRight {
		t.Errorf("clock's top-right corner at (%v, %v), want the safe area's (%v, %v)", right, top, safeRight, safeTop)
	}
	if _, _, _, bottom := o.titleBar.canvasBox(1); bottom != safeBottom {
		t.Errorf("title bar bottom %v, want the safe area's %v", bottom, safeBottom)
	}
}

// TestRaceOverlayScalesWithWindow - a smaller window draws the same canvas:
// each part sits at the same canvas spot, its text scaled with it.
func TestRaceOverlayScalesWithWindow(t *testing.T) {
	full, half := laidOutRaceOverlay(t, 1), laidOutRaceOverlay(t, 0.5)
	for _, o := range []*raceOverlay{full, half} { // a title at its own size: a shrunk one fits each scale on its own
		o.setTitle("VSRC Day 2 Regatta - May 9th, 2026")
		o.layout.Layout(nil, overlayWindowSize(o.layout.k))
	}
	if half.title.TextSize != full.title.TextSize/2 || half.rows[0].TextSize != full.rows[0].TextSize/2 {
		t.Errorf("text sizes %v / %v at half scale, want half of %v / %v",
			half.title.TextSize, half.rows[0].TextSize, full.title.TextSize, full.rows[0].TextSize)
	}
	pairs := map[string][2]*overlayPart{
		"clock": {full.clock, half.clock}, "lanes": {full.lanes, half.lanes}, "title bar": {full.titleBar, half.titleBar},
	}
	for name, p := range pairs {
		fl, ft, fr, fb := p[0].canvasBox(1)
		hl, ht, hr, hb := p[1].canvasBox(0.5)
		// Text measures a little off linear at another size (hinting); a
		// few canvas pixels is the same spot on a 1080p stream.
		for _, d := range []float32{fl - hl, ft - ht, fr - hr, fb - hb} {
			if math.Abs(float64(d)) > 16 {
				t.Errorf("%s at half scale (%v, %v)-(%v, %v), want about (%v, %v)-(%v, %v)", name, hl, ht, hr, hb, fl, ft, fr, fb)
				break
			}
		}
	}
}

// TestOverlayTitleShrinksToFit - a title too long for the safe width is
// drawn smaller to fit; a usual one keeps the title bar's size.
func TestOverlayTitleShrinksToFit(t *testing.T) {
	o := laidOutRaceOverlay(t, 1)
	if o.title.TextSize >= titleBarSize {
		t.Errorf("long title at %v, want smaller than %v", o.title.TextSize, titleBarSize)
	}
	o.setTitle("VSRC Day 2 Regatta - May 9th, 2026")
	if o.title.TextSize != titleBarSize {
		t.Errorf("usual title at %v, want %v", o.title.TextSize, titleBarSize)
	}
}
