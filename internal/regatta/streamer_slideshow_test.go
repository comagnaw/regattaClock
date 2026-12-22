package regatta

import (
	"fmt"
	"reflect"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// threeRaceSchedule - twoRaceSchedule plus a race 3, for the cycle order.
func threeRaceSchedule() *store.Schedule {
	sch := twoRaceSchedule()
	sch.Races = append(sch.Races, store.ScheduleRace{RaceNumber: 3, BoatClass: "N8", BoatCount: 2,
		Lanes: map[int]store.ScheduleEntry{1: {SchoolName: "E"}, 2: {SchoolName: "F"}}})
	return sch
}

func finishLog(results ...store.RaceResult) *store.FinishLog {
	f := &store.FinishLog{Races: map[int]store.RaceResult{}}
	for _, res := range results {
		f.Races[res.RaceNumber] = res
	}
	return f
}

// TestStreamerSlideshowRunsAllSession - there is no control: the slideshow
// runs from the start of the session, with no slide until a race is
// approved, and the first approved result goes up at once. It never touches
// the Results Overlay.
func TestStreamerSlideshowRunsAllSession(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	ss := r.onAir.slides

	if ss.grid.root.Visible() || ss.race != 0 {
		t.Errorf("with no approved result: slide visible %v, race %d", ss.grid.root.Visible(), ss.race)
	}
	if want := fmt.Sprintf(common.WindowTitleFormat, common.AppTitle, common.OnAirIntermissionOverlayTitle); ss.win.win.Title() != want {
		t.Errorf("title = %q, want %q", ss.win.win.Title(), want)
	}

	pushPrimary(r, nil, finishLog(approvedResult(2, "07:01.0")))
	if !ss.grid.root.Visible() || ss.race != 2 || ss.grid.heading.Text != "#2 V4" {
		t.Errorf("after an approval: slide visible %v, race %d, heading %q; want race 2 at once",
			ss.grid.root.Visible(), ss.race, ss.grid.heading.Text)
	}
	if w := r.onAir.windows[onAirResults]; w.race != 0 || r.onAir.results.grid.root.Visible() {
		t.Error("the slideshow touched the Results Overlay")
	}

	// A later approval does not jump the queue: the current slide stays
	// until the next step.
	pushPrimary(r, nil, finishLog(approvedResult(1, "07:00.0"), approvedResult(2, "07:01.0")))
	if ss.race != 2 {
		t.Errorf("a new approval moved the slide to race %d mid-dwell", ss.race)
	}
	r.advanceSlide()
	if ss.race != 1 {
		t.Errorf("next slide = race %d, want the newly approved race 1 (wrapping round in schedule order)", ss.race)
	}
}

// TestStreamerSlideshowCyclesApprovedInScheduleOrder - approved races only,
// in schedule order, looping; the list is re-read at every step, so races
// join and drop out mid-show, and with none the window blanks and keeps going.
func TestStreamerSlideshowCyclesApprovedInScheduleOrder(t *testing.T) {
	sch := threeRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	cancelled := approvedResult(2, "07:02.0")
	cancelled.Cancelled = &store.Cancellation{}
	pushPrimary(r, nil, finishLog(approvedResult(1, "07:01.0"), cancelled, approvedResult(3, "07:03.0")))
	ss := r.onAir.slides

	var seen []int
	for range 4 {
		seen = append(seen, ss.race)
		r.blankSlide()
		r.advanceSlide()
	}
	if want := []int{1, 3, 1, 3}; !reflect.DeepEqual(seen, want) {
		t.Errorf("slides = %v, want %v (approved only, schedule order, looping; cancelled race 2 left out)", seen, want)
	}

	// Race 2 approved during the break joins in order; race 3 un-approved drops out.
	unapproved := approvedResult(3, "07:03.0")
	unapproved.Approved = false
	pushPrimary(r, nil, finishLog(approvedResult(1, "07:01.0"), approvedResult(2, "07:02.0"), unapproved))
	seen = nil
	for range 3 {
		seen = append(seen, ss.race)
		r.advanceSlide()
	}
	if want := []int{1, 2, 1}; !reflect.DeepEqual(seen, want) {
		t.Errorf("after changes, slides = %v, want %v", seen, want)
	}

	// Nothing approved: blank, still running, and it picks up again.
	pushPrimary(r, nil, finishLog())
	r.advanceSlide()
	if ss.race != 0 || ss.grid.root.Visible() {
		t.Errorf("none approved: race %d, slide visible %v", ss.race, ss.grid.root.Visible())
	}
	pushPrimary(r, nil, finishLog(approvedResult(3, "07:03.0")))
	r.advanceSlide()
	if ss.race != 3 || !ss.grid.root.Visible() {
		t.Errorf("after a new approval: race %d, visible %v", ss.race, ss.grid.root.Visible())
	}
}

// TestStreamerSlideshowBlankAndReusesGrid - between slides the window goes
// blank, and every slide is the same grid with new text: no new canvas
// objects, so a long break builds nothing up.
func TestStreamerSlideshowBlankAndReusesGrid(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, nil, finishLog(approvedResult(1, "07:01.0"), approvedResult(2, "07:02.0")))
	ss := r.onAir.slides
	root, cell := ss.grid.root, ss.grid.cells[0][0]

	r.blankSlide()
	if ss.grid.root.Visible() {
		t.Error("not blank between slides")
	}
	r.advanceSlide()
	if !ss.grid.root.Visible() || ss.race != 2 {
		t.Fatalf("next slide: visible %v, race %d", ss.grid.root.Visible(), ss.race)
	}
	if ss.overlay.slide.obj != root || ss.grid.root != root || ss.grid.cells[0][0] != cell || len(ss.overlay.stage.Objects) != 4 { // title bar, slide, message, time of day
		t.Error("a slide built new canvas objects instead of reusing the grid")
	}
}

// TestStreamerSlideshowSlideMatchesResultsOverlay - a slide is laid out
// exactly like the Results Overlay's table for the same race.
func TestStreamerSlideshowSlideMatchesResultsOverlay(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, nil, finishLog(approvedResult(1, "07:01.0")))
	ss := r.onAir.slides
	test.Tap(r.rows[1].onAirResultsBtn)

	slide := onAirTexts(t, ss.grid.root)
	results := onAirTexts(t, r.onAir.results.grid.root)
	if !reflect.DeepEqual(slide, results) {
		t.Errorf("slide %q differs from the Results Overlay %q", slide, results)
	}
	if a, b := ss.grid.root.MinSize(), r.onAir.results.grid.root.MinSize(); a != b {
		t.Errorf("slide %v, want the Results Overlay's table size %v", a, b)
	}
}

// TestStreamerIntermissionLayout - the slide, the break message, the time
// of day and the title bar sit inside graphics safe, each below the one
// before, with a six-lane race up.
func TestStreamerIntermissionLayout(t *testing.T) {
	sch := twoRaceSchedule()
	sch.Races[0].Lanes = map[int]store.ScheduleEntry{}
	for lane := 1; lane <= 6; lane++ {
		sch.Races[0].Lanes[lane] = store.ScheduleEntry{SchoolName: "Thomas Jefferson High School for Science and Technology"}
	}
	sch.Races[0].BoatCount = 6
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, nil, finishLog(approvedResult(1, "07:01.0")))
	ss := r.onAir.slides
	o := ss.overlay
	o.setMessage("Weather Delay - Resuming at 13:37")
	o.layout.Layout(nil, overlayWindowSize(o.layout.k))

	parts := []*overlayPart{o.slide, o.msgPart, o.timeOfDay, o.titleBar}
	for i, p := range parts {
		l, tp, rt, b := p.canvasBox(o.layout.k)
		if l < safeLeft || tp < safeTop || rt > safeRight || b > safeBottom {
			t.Errorf("part %d (%v, %v)-(%v, %v) outside graphics safe", i, l, tp, rt, b)
		}
		if i > 0 {
			if _, _, _, above := parts[i-1].canvasBox(o.layout.k); tp < above {
				t.Errorf("part %d top %v runs into the part above, bottom %v", i, tp, above)
			}
		}
	}
}

// TestStreamerTimeOfDayTicks - the ticker repaints the time of day only when
// it changes.
func TestStreamerTimeOfDayTicks(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	r.onAir.timeOfDay.Text = "stale"
	shown := r.onAir.tickTimeOfDay(common.EmptyString)
	if r.onAir.timeOfDay.Text != shown || shown == "stale" {
		t.Errorf("tick: shown %q, returned %q", r.onAir.timeOfDay.Text, shown)
	}
	r.onAir.timeOfDay.Text = "untouched"
	if got := r.onAir.tickTimeOfDay(shown); got == shown && r.onAir.timeOfDay.Text != "untouched" {
		t.Error("an unchanged time of day was repainted")
	}
}

// TestStreamerIntermissionCloseIgnored - the Intermission Overlay's close
// button does nothing: the slideshow runs on and the overlay stays for OBS.
// Switch Persona closes it.
func TestStreamerIntermissionCloseIgnored(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, nil, finishLog(approvedResult(1, "07:01.0")))
	ss := r.onAir.slides

	pressClose(t, ss.win.win)
	if !ss.grid.root.Visible() || ss.race != 1 {
		t.Errorf("close button: slide visible %v, race %d; want it ignored", ss.grid.root.Visible(), ss.race)
	}
	if _, open := windowOpen(r, ss.win.win); !open {
		t.Error("the close button closed the Intermission Overlay")
	}

	r.closeOnAirWindows()
	if _, open := windowOpen(r, ss.win.win); open {
		t.Error("Intermission Overlay still open after the session's on-air windows closed")
	}
}

// TestStreamerSlideshowRunnerHalts - the cycle's goroutine exits promptly
// when the session's overlays close, and a second halt is a no-op. It is
// halted long before its first step, so it never renders (known-issues.md).
func TestStreamerSlideshowRunnerHalts(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	ss := r.onAir.slides
	r.startSlideshowRunner()
	if ss.stop == nil {
		t.Fatal("no slideshow goroutine running")
	}
	stopWithTimeout(t, r.closeOnAirWindows)
	stopWithTimeout(t, ss.haltRunner)
	if ss.stop != nil {
		t.Error("runner still recorded after the overlays closed")
	}
}
