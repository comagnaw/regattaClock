package regatta

import (
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// startedStreamer starts a Streamer session on sch, the way the picker does
// for Awards, with the watcher and on-air windows torn down on cleanup. The
// wall clock's ticker is stopped at once: under Fyne's test driver its
// fyne.Do repaint would run on the ticker goroutine, concurrently with the
// test's own renders (docs/features/testing/known-issues.md). A test drives
// ticks itself with streamer.tick.
func startedStreamer(t *testing.T, sch *store.Schedule, root string) *Regatta {
	t.Helper()
	app := test.NewTempApp(t)
	r := NewTimer(app)
	stopWatch(t, r)
	r.startSession(timerSession(t, "stm", root), sch)
	quiesceWatcher(t, r)
	stopWithTimeout(t, r.onAir.haltTicker)
	t.Cleanup(r.closeOnAirWindows)
	return r
}

// findButtonDeep is findButtonByLabel that also looks inside widgets (a
// dialog is one), through their renderers.
func findButtonDeep(t *testing.T, o fyne.CanvasObject, label string) *widget.Button {
	t.Helper()
	switch v := o.(type) {
	case *widget.Button:
		if v.Text == label {
			return v
		}
		return nil
	case *fyne.Container:
		for _, c := range v.Objects {
			if b := findButtonDeep(t, c, label); b != nil {
				return b
			}
		}
	case fyne.Widget:
		for _, c := range test.TempWidgetRenderer(t, v).Objects() {
			if b := findButtonDeep(t, c, label); b != nil {
				return b
			}
		}
	}
	return nil
}

// streamerKey / startedRec / approvedResult - fixtures for the primary
// team's mirrored logs.
func streamerKey(sch *store.Schedule) string { return store.RegattaKey(sch.Name, sch.Date) }

func startedRec(n int, minsAgo int) store.StartRecord {
	return store.StartRecord{RaceNumber: n, StartedAt: tm(-minsAgo), Display: "08:00:00.0"}
}

func approvedResult(n int, time1 string) store.RaceResult {
	return store.RaceResult{RaceNumber: n, Approved: true, WinningTime: time1, Rows: []store.LapRow{
		{Lane: 1, Place: "1", Time: time1}, {Lane: 2, Place: "2", Time: "07:12.0"},
	}}
}

// pushPrimary feeds the primary team's logs to the session as the watcher
// would.
func pushPrimary(r *Regatta, start *store.StartLog, finish *store.FinishLog) {
	r.onDirectorTeamChanged(persona.TeamPrimary, start, finish)
}

func onAirTitles(r *Regatta) []string {
	var out []string
	for _, w := range r.onAir.windows {
		out = append(out, w.win.Title())
	}
	return out
}

// closeIntercepted reads the test window's close-intercept callback, which
// fyne exposes no getter for.
func closeIntercepted(w fyne.Window) bool {
	f := reflect.ValueOf(w).Elem().FieldByName("onCloseIntercepted")
	return f.IsValid() && !f.IsNil()
}

// pressClose runs a window's close-intercept callback, as the OS close
// button does under the GLFW driver.
func pressClose(t *testing.T, w fyne.Window) {
	t.Helper()
	f := reflect.ValueOf(w).Elem().FieldByName("onCloseIntercepted")
	if !f.IsValid() || f.IsNil() {
		t.Fatal("no close intercept")
	}
	reflect.NewAt(f.Type(), f.Addr().UnsafePointer()).Elem().Interface().(func())()
}

func TestStreamerStartupCreatesHiddenBlankOnAirWindows(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))

	if r.onAir == nil {
		t.Fatal("on-air windows not opened")
	}
	want := []string{
		fmt.Sprintf(common.WindowTitleFormat, common.AppTitle, common.OnAirClockTitle),
		fmt.Sprintf(common.WindowTitleFormat, common.AppTitle, common.OnAirLanesTitle),
		fmt.Sprintf(common.WindowTitleFormat, common.AppTitle, common.OnAirResultsTitle),
	}
	if got := onAirTitles(r); !reflect.DeepEqual(got, want) {
		t.Errorf("titles = %v, want %v", got, want)
	}
	for _, w := range r.onAir.windows {
		if !w.win.FixedSize() {
			t.Errorf("%s: not fixed size", w.name)
		}
		if !closeIntercepted(w.win) {
			t.Errorf("%s: close button not intercepted", w.name)
		}
		if w.race != 0 || len(w.slot.Objects) != 0 {
			t.Errorf("%s: not blank at startup (race %d)", w.name, w.race)
		}
		if w.visible {
			t.Errorf("%s: shown at startup; the race tree must stay in front", w.name)
		}
		if bg := onAirBackground(w); bg != color.Color(uitheme.OnAirKey) {
			t.Errorf("%s: background %v, want the chroma key green %v", w.name, bg, uitheme.OnAirKey)
		}
	}
	if w := r.window.Canvas().Size().Width; w < r.window.Content().MinSize().Width {
		t.Errorf("window %v narrower than its race tree %v", w, r.window.Content().MinSize().Width)
	}
	if r.startLog != nil || r.finishLog != nil {
		t.Error("Streamer must not hydrate logs of its own - it owns no timing file")
	}
	if r.session.WritePath() != "" {
		t.Error("Streamer must have no write path")
	}
}

// TestStreamerRowHasTwoOnAirButtons - Show Race (clock and lanes together)
// needs only boats, not a start: the STM puts the race up before it starts.
// Show Results needs an approved result.
func TestStreamerRowHasTwoOnAirButtons(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))

	row := r.rows[1]
	if row.raceBtn.Text != common.ShowRaceButtonText || row.raceBtn.Disabled() {
		t.Errorf("Show Race = %q, disabled %v, for a race with boats and no start", row.raceBtn.Text, row.raceBtn.Disabled())
	}
	if !row.onAirResultsBtn.Disabled() {
		t.Error("Show Results enabled with no approved result")
	}
}

func TestStreamerShowClearRaceKeepsWindowsAndTitles(t *testing.T) {
	sch := twoRaceSchedule()
	sch.Races[0].Lanes[1] = store.ScheduleEntry{SchoolName: "A Very Long School Name Academy"}
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: startedRec(1, 2)}}, nil)
	titles := onAirTitles(r)
	w := r.onAir.windows[onAirClock]

	lanes := r.onAir.windows[onAirLanes]

	test.Tap(r.rows[1].raceBtn)
	if w.race != 1 || len(w.slot.Objects) == 0 {
		t.Fatalf("clock not showing race 1 (race %d)", w.race)
	}
	if lanes.race != 1 || !lanes.visible {
		t.Errorf("Show Race left the lanes on race %d (visible %v)", lanes.race, lanes.visible)
	}
	if r.rows[1].raceBtn.Text != common.ClearRaceButtonText {
		t.Errorf("button = %q, want %q", r.rows[1].raceBtn.Text, common.ClearRaceButtonText)
	}
	if got := r.onAir.clockTime.Text; !strings.HasPrefix(got, "02:0") {
		t.Errorf("elapsed = %q, want about two minutes", got)
	}
	// The clock shows the time, over a winning-time line kept blank until the
	// first finish - no title: that is on the lanes window.
	if got := onAirTexts(t, w.slot); len(got) != 2 || got[0] != r.onAir.clockTime.Text || got[1] != " " {
		t.Errorf("clock window texts = %q, want the time over a blank winning-time line", got)
	}
	clockSize, lanesSize := w.win.Canvas().Size(), r.onAir.windows[onAirLanes].win.Canvas().Size()
	if clockSize.Width != lanesSize.Width {
		t.Errorf("clock window width %v, want the lanes window's %v", clockSize.Width, lanesSize.Width)
	}
	if need := w.slot.Objects[0].MinSize(); clockSize.Width+1 < need.Width {
		t.Errorf("clock window width %v cuts off its face %v", clockSize.Width, need.Width)
	}
	if need := w.slot.Objects[0].MinSize(); clockSize.Height > need.Height+1 || clockSize.Height+1 < need.Height {
		t.Errorf("clock window height %v, want its face's %v", clockSize.Height, need.Height)
	}

	test.Tap(r.rows[1].raceBtn)
	if w.race != 0 || len(w.slot.Objects) != 0 || lanes.race != 0 || len(lanes.slot.Objects) != 0 {
		t.Error("Clear Race did not blank both the clock and the lanes")
	}
	if r.rows[1].raceBtn.Text != common.ShowRaceButtonText {
		t.Errorf("button = %q after clear", r.rows[1].raceBtn.Text)
	}
	if got := onAirTitles(r); !reflect.DeepEqual(got, titles) {
		t.Errorf("titles changed: %v -> %v", titles, got)
	}
	if _, open := windowOpen(r, w.win); !open {
		t.Error("clearing closed the window")
	}
}

func windowOpen(r *Regatta, w fyne.Window) (int, bool) {
	for i, o := range r.App.Driver().AllWindows() {
		if o == w {
			return i, true
		}
	}
	return -1, false
}

func TestStreamerSwitchNeedsConfirmation(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{
		1: startedRec(1, 2), 2: startedRec(2, 1),
	}}, nil)
	w := r.onAir.windows[onAirClock]
	lanes := r.onAir.windows[onAirLanes]

	test.Tap(r.rows[1].raceBtn)
	test.Tap(r.rows[2].raceBtn)
	if w.race != 1 || lanes.race != 1 {
		t.Fatalf("clock/lanes switched to race %d/%d before the dialog was confirmed", w.race, lanes.race)
	}
	overlays := r.window.Canvas().Overlays().List()
	if len(overlays) != 1 {
		t.Fatalf("%d dialogs on the race-tree window, want one for the clock and lanes together", len(overlays))
	}
	want := fmt.Sprintf(common.OnAirRaceSwitchFormat, 1, 2)
	if got := onAirTexts(t, overlays[0]); !containsText(got, want) {
		t.Errorf("switch dialog %q does not ask %q", got, want)
	}
	for _, ow := range r.onAir.windows {
		if len(ow.win.Canvas().Overlays().List()) != 0 {
			t.Errorf("%s: a dialog was drawn in an on-air window", ow.name)
		}
	}

	cancel := findButtonDeep(t, overlays[len(overlays)-1], common.CancelButtonText)
	if cancel == nil {
		t.Fatal("no Cancel on the switch dialog")
	}
	test.Tap(cancel)
	if w.race != 1 || lanes.race != 1 {
		t.Errorf("Cancel changed the clock/lanes to race %d/%d", w.race, lanes.race)
	}

	test.Tap(r.rows[2].raceBtn)
	overlays = r.window.Canvas().Overlays().List()
	sw := findButtonDeep(t, overlays[len(overlays)-1], common.OnAirSwitchConfirmText)
	if sw == nil {
		t.Fatal("no Switch on the dialog")
	}
	test.Tap(sw)
	if w.race != 2 || lanes.race != 2 {
		t.Errorf("Switch left the clock/lanes on race %d/%d", w.race, lanes.race)
	}
	if n := len(r.window.Canvas().Overlays().List()); n != 0 {
		t.Errorf("%d dialogs left after one Switch, want none", n)
	}
	if r.rows[1].raceBtn.Text != common.ShowRaceButtonText || r.rows[2].raceBtn.Text != common.ClearRaceButtonText {
		t.Errorf("buttons = %q / %q after switching", r.rows[1].raceBtn.Text, r.rows[2].raceBtn.Text)
	}
}

func TestStreamerClockIgnoresApprovalAndFollowsCorrections(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: startedRec(1, 2)}}, nil)
	test.Tap(r.rows[1].raceBtn)

	pushPrimary(r, nil, &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult(1, "07:01.0")}})
	if w := r.onAir.windows[onAirClock]; w.race != 1 || !r.onAir.clockOn {
		t.Error("an Approved result stopped or cleared the clock")
	}

	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: startedRec(1, 5)}}, nil)
	if got := r.onAir.clockTime.Text; !strings.HasPrefix(got, "05:0") {
		t.Errorf("elapsed = %q after a start correction, want about five minutes", got)
	}
}

// TestStreamerClockWaitsAtZeroForTheStart - Show Race before the start puts
// the clock up at zero; it starts by itself when the ST's start arrives, and
// a cleared start puts it back to zero to wait again. None of it is a held
// window: no race-tree warning.
func TestStreamerClockWaitsAtZeroForTheStart(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	w := r.onAir.windows[onAirClock]
	zero := "00:00.0"

	test.Tap(r.rows[1].raceBtn)
	if w.race != 1 || !w.visible || r.onAir.clockTime.Text != zero || r.onAir.clockOn {
		t.Fatalf("before the start: race %d, visible %v, clock %q running %v; want race 1 at %s, stopped",
			w.race, w.visible, r.onAir.clockTime.Text, r.onAir.clockOn, zero)
	}

	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: startedRec(1, 2)}}, nil)
	if !r.onAir.clockOn || !strings.HasPrefix(r.onAir.clockTime.Text, "02:0") {
		t.Errorf("start arrived: clock %q running %v, want about two minutes, running", r.onAir.clockTime.Text, r.onAir.clockOn)
	}

	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: {RaceNumber: 1}}}, nil)
	if w.race != 1 || len(w.slot.Objects) == 0 {
		t.Fatal("a cleared start blanked or retargeted the clock")
	}
	if r.onAir.clockOn || r.onAir.clockTime.Text != zero {
		t.Errorf("start cleared: clock %q running %v, want %s, stopped", r.onAir.clockTime.Text, r.onAir.clockOn, zero)
	}
	if r.onAirBanner.Visible() {
		t.Error("a clock waiting for its start is not a held window: no warning")
	}
}

func TestStreamerTickerAdvancesClock(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: startedRec(1, 2)}}, nil)
	test.Tap(r.rows[1].raceBtn)
	first := r.onAir.clockTime.Text

	time.Sleep(150 * time.Millisecond) // past the next tenth
	if got := r.onAir.tick(first); got == first || r.onAir.clockTime.Text != got {
		t.Errorf("tick: shown %q, returned %q, started at %q", r.onAir.clockTime.Text, got, first)
	}

	// A stopped clock does not repaint.
	r.onAir.stopClock()
	held := r.onAir.clockTime.Text
	time.Sleep(150 * time.Millisecond)
	r.onAir.tick(common.EmptyString)
	if r.onAir.clockTime.Text != held {
		t.Errorf("stopped clock repainted: %q -> %q", held, r.onAir.clockTime.Text)
	}
}

func TestStreamerLanesWindowLiveAndScratch(t *testing.T) {
	sch := twoRaceSchedule()
	sch.Races[0].Lanes[3] = store.ScheduleEntry{SchoolName: "Scratch U", Status: store.StatusScratched}
	sch.Races[0].Lanes[4] = store.ScheduleEntry{}
	sch.Races[0].BoatCount = 3
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	w := r.onAir.windows[onAirLanes]

	test.Tap(r.rows[1].raceBtn)
	got := onAirTexts(t, w.slot)
	for _, want := range []string{"#1 V8", "1  A", "2  B", "3  Scratch U (SCR)"} {
		if !containsText(got, want) {
			t.Errorf("lanes %v missing %q", got, want)
		}
	}
	if containsText(got, "4  ") {
		t.Errorf("lanes %v show an empty lane", got)
	}

	// A change to another race does not redraw; a change to this one does.
	drawn := w.slot.Objects[0]
	sch2 := *sch
	sch2.Races = append([]store.ScheduleRace(nil), sch.Races...)
	sch2.Races[1].Lanes = map[int]store.ScheduleEntry{1: {SchoolName: "C"}, 2: {SchoolName: "Z"}}
	r.onScheduleChanged(&sch2)
	if w.slot.Objects[0] != drawn {
		t.Error("lanes redrawn for a change to a different race")
	}
	sch3 := sch2
	sch3.Races = append([]store.ScheduleRace(nil), sch2.Races...)
	sch3.Races[0].Lanes = map[int]store.ScheduleEntry{1: {SchoolName: "A"}, 2: {SchoolName: "Q"}}
	sch3.Races[0].BoatCount = 2
	r.onScheduleChanged(&sch3)
	if !containsText(onAirTexts(t, w.slot), "2  Q") {
		t.Errorf("lanes %v did not follow the schedule change", onAirTexts(t, w.slot))
	}
	if w.race != 1 {
		t.Error("a schedule change retargeted the lanes window")
	}
}

func TestStreamerResultsGatedLiveAndHeld(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	w := r.onAir.windows[onAirResults]

	unapproved := approvedResult(1, "07:01.0")
	unapproved.Approved = false
	pushPrimary(r, nil, &store.FinishLog{Races: map[int]store.RaceResult{1: unapproved}})
	if !r.rows[1].onAirResultsBtn.Disabled() {
		t.Fatal("Show Results enabled before approval")
	}

	pushPrimary(r, nil, &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult(1, "07:01.0")}})
	test.Tap(r.rows[1].onAirResultsBtn)
	if w.race != 1 || !containsText(onAirTexts(t, w.slot), "07:01.0") {
		t.Fatalf("results window %v does not show race 1's result", onAirTexts(t, w.slot))
	}

	// A revised, still-approved result redraws.
	pushPrimary(r, nil, &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult(1, "07:00.5")}})
	if !containsText(onAirTexts(t, w.slot), "07:00.5") {
		t.Errorf("results %v did not follow the revision", onAirTexts(t, w.slot))
	}

	// Un-approved: hold the last approved version and warn on the tree.
	revoked := approvedResult(1, "06:59.9")
	revoked.Approved = false
	pushPrimary(r, nil, &store.FinishLog{Races: map[int]store.RaceResult{1: revoked}})
	got := onAirTexts(t, w.slot)
	if w.race != 1 || !containsText(got, "07:00.5") || containsText(got, "06:59.9") {
		t.Errorf("un-approval did not hold the last approved result: %v", got)
	}
	if !r.onAirBanner.Visible() {
		t.Error("no race-tree warning for the held result")
	}
	if r.rows[1].onAirResultsBtn.Disabled() {
		t.Error("Clear Results must stay available for a held window")
	}
}

func TestStreamerSwitchPersonaClosesOnAirWindows(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	wins := []fyne.Window{}
	for _, w := range r.onAir.windows {
		wins = append(wins, w.win)
	}

	r.switchPersona()
	if r.onAir != nil {
		t.Error("on-air state left behind after switching persona")
	}
	for _, w := range wins {
		if _, open := windowOpen(r, w); open {
			t.Errorf("%q still open after switching persona", w.Title())
		}
	}
}

// onAirTexts collects every canvas.Text and Label string under o.
func onAirTexts(t *testing.T, o fyne.CanvasObject) []string {
	t.Helper()
	var out []string
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *canvas.Text:
			out = append(out, v.Text)
		case *widget.Label:
			out = append(out, v.Text)
		case *fyne.Container:
			for _, c := range v.Objects {
				walk(c)
			}
		case fyne.Widget:
			for _, c := range test.TempWidgetRenderer(t, v).Objects() {
				walk(c)
			}
		}
	}
	walk(o)
	return out
}

func containsText(texts []string, want string) bool {
	for _, s := range texts {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

// TestStreamerTickerGoroutineHalts - the session ticker exits promptly when
// halted, and a second halt is a no-op. No clock is running, so it never
// renders (known-issues.md).
func TestStreamerTickerGoroutineHalts(t *testing.T) {
	s := &streamer{stopTicker: make(chan struct{}), tickerDone: make(chan struct{})}
	go s.runTicker()
	time.Sleep(3 * onAirTick)
	stopWithTimeout(t, s.haltTicker)
	stopWithTimeout(t, s.haltTicker)
}

func TestStreamerRaceButtonsOpenAndRefreshWindows(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{
		1: startedRec(1, 2), 2: startedRec(2, 1),
	}}, nil)
	clockWin := r.onAir.windows[onAirClock]
	title := clockWin.win.Title()

	// Show Race opens the hidden windows with the race in them, each moved to
	// its stacking spot once (the test driver has no native window to move).
	if clockWin.placed {
		t.Error("clock window placed before it was first shown")
	}
	test.Tap(r.rows[1].raceBtn)
	if !clockWin.visible || clockWin.race != 1 || len(clockWin.slot.Objects) == 0 {
		t.Fatalf("Show Race: visible %v, race %d", clockWin.visible, clockWin.race)
	}
	if lanesWin := r.onAir.windows[onAirLanes]; !lanesWin.visible || lanesWin.race != 1 || !lanesWin.placed {
		t.Errorf("Show Race: lanes visible %v, race %d, placed %v", lanesWin.visible, lanesWin.race, lanesWin.placed)
	}
	if !clockWin.placed {
		t.Error("clock window not placed on first show")
	}
	if r.onAir.windows[onAirResults].visible {
		t.Error("Results opened by Show Race")
	}

	// Clear blanks it but keeps it on screen, for OBS.
	test.Tap(r.rows[1].raceBtn)
	if !clockWin.visible || clockWin.race != 0 || len(clockWin.slot.Objects) != 0 {
		t.Errorf("Clear: visible %v, race %d", clockWin.visible, clockWin.race)
	}

	// The window's close button hides it, keeping what it shows; the next
	// race button brings it back.
	test.Tap(r.rows[1].raceBtn)
	pressClose(t, clockWin.win)
	if clockWin.visible || clockWin.race != 1 || len(clockWin.slot.Objects) == 0 {
		t.Errorf("close button: visible %v, race %d", clockWin.visible, clockWin.race)
	}
	if _, open := windowOpen(r, clockWin.win); !open {
		t.Error("the close button closed the window instead of hiding it")
	}
	test.Tap(r.rows[2].raceBtn)
	overlays := r.window.Canvas().Overlays().List()
	test.Tap(findButtonDeep(t, overlays[len(overlays)-1], common.OnAirSwitchConfirmText))
	if !clockWin.visible || clockWin.race != 2 {
		t.Errorf("switch after close: visible %v, race %d", clockWin.visible, clockWin.race)
	}
	if clockWin.win.Title() != title {
		t.Errorf("title changed: %q -> %q", title, clockWin.win.Title())
	}

}

// laneRowTexts returns the lanes window's heading and row texts, in order.
func laneRowTexts(t *testing.T, w *onAirWindow) (string, []string) {
	t.Helper()
	padded := w.slot.Objects[0].(*fyne.Container)
	box := padded.Objects[0].(*fyne.Container)
	heading := box.Objects[0].(*canvas.Text).Text
	var rows []string
	for _, o := range box.Objects[2:] { // [1] is the blank line under the title
		rows = append(rows, o.(*canvas.Text).Text)
	}
	return heading, rows
}

func TestStreamerLanesTopAlignedSixRowsTightWindow(t *testing.T) {
	sch := twoRaceSchedule()
	sch.Races[0].Lanes = map[int]store.ScheduleEntry{
		1: {SchoolName: "A"}, 2: {SchoolName: "B"}, 3: {SchoolName: "C"},
		4: {SchoolName: "D"}, 5: {SchoolName: "A Very Long School Name Academy"},
	}
	sch.Races[0].BoatCount = 5
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	w := r.onAir.windows[onAirLanes]
	test.Tap(r.rows[1].raceBtn)

	heading, rows := laneRowTexts(t, w)
	if heading != onAirLanesTitleIndent+"#1 V8" {
		t.Errorf("heading = %q", heading)
	}
	box := w.slot.Objects[0].(*fyne.Container).Objects[0].(*fyne.Container)
	// As the old lane-image PNGs: the title in the lanes' own type, then a
	// blank line a full row tall, then the lanes.
	head, blank, first := box.Objects[0].(*canvas.Text), box.Objects[1].(*canvas.Text), box.Objects[2].(*canvas.Text)
	if head.TextSize != first.TextSize || head.TextStyle != first.TextStyle || head.Alignment != fyne.TextAlignLeading {
		t.Errorf("lanes heading size %v style %+v align %v, want the lane rows' %v %+v, leading",
			head.TextSize, head.TextStyle, head.Alignment, first.TextSize, first.TextStyle)
	}
	if blank.Text != " " || blank.Size().Height != first.Size().Height {
		t.Errorf("no full blank line under the title: %q, height %v vs a lane row's %v", blank.Text, blank.Size().Height, first.Size().Height)
	}
	want := []string{"1  A", "2  B", "3  C", "4  D", "5  A Very Long School Name Academy", " "}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %q, want %q (lane 6 empty at the bottom)", rows, want)
	}

	// The window is the content's own height, and its width plus the
	// long-name buffer: no other spare room beyond the margin.
	need, have := w.slot.Objects[0].MinSize(), w.win.Canvas().Size()
	if have.Width > need.Width+onAirLanesWidthBuffer+1 || have.Height > need.Height+1 {
		t.Errorf("lanes window %v is larger than its content %v plus the width buffer", have, need)
	}
	if have.Width+1 < need.Width+onAirLanesWidthBuffer {
		t.Errorf("lanes window %v lacks the %v width buffer over %v", have, onAirLanesWidthBuffer, need)
	}
	if have.Width+1 < need.Width || have.Height+1 < need.Height {
		t.Errorf("lanes window %v cuts off its content %v", have, need)
	}

	// A two-lane race fills the same six-row box.
	test.Tap(r.rows[2].raceBtn)
	overlays := r.window.Canvas().Overlays().List()
	test.Tap(findButtonDeep(t, overlays[len(overlays)-1], common.OnAirSwitchConfirmText))
	_, rows = laneRowTexts(t, w)
	if len(rows) != onAirLaneRows || rows[2] != " " {
		t.Errorf("race 2 rows = %q, want two lanes then empty rows", rows)
	}
	if got := w.win.Canvas().Size(); got != have {
		t.Errorf("lanes window resized from %v to %v for a smaller race", have, got)
	}
}

// resultTable returns the results window's heading and its table as columns
// of text (column heading first), in order.
func resultTable(t *testing.T, w *onAirWindow) (string, [][]string) {
	t.Helper()
	box := w.slot.Objects[0].(*fyne.Container).Objects[0].(*fyne.Container)
	heading := box.Objects[0].(*canvas.Text)
	if heading.Color != uitheme.White {
		t.Errorf("heading colour = %v, want white", heading.Color)
	}
	var cols [][]string
	for _, padded := range box.Objects[1].(*fyne.Container).Objects[0].(*fyne.Container).Objects {
		var col []string
		for _, o := range padded.(*fyne.Container).Objects[0].(*fyne.Container).Objects {
			c := o.(*canvas.Text)
			if c.Color != uitheme.White {
				t.Errorf("cell %q colour = %v, want white", c.Text, c.Color)
			}
			col = append(col, c.Text)
		}
		cols = append(cols, col)
	}
	return heading.Text, cols
}

func TestStreamerResultsWebLayout(t *testing.T) {
	seed := 3
	sch := twoRaceSchedule()
	sch.Races[0].Lanes = map[int]store.ScheduleEntry{
		1: {SchoolName: "A", AdditionalInfo: "3 B boat", Seed: &seed},
		2: {SchoolName: "B"},
		3: {SchoolName: "C", Status: store.StatusScratched},
		4: {SchoolName: "D", Status: store.StatusExhibition, Athletes: "Smith, Jones"},
	}
	sch.Races[0].BoatCount = 4
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	res := store.RaceResult{RaceNumber: 1, Approved: true, WinningTime: "07:01.0", Rows: []store.LapRow{
		{Lane: 2, Place: "1", Split: "", Time: "07:01.0"},
		{Lane: 4, Place: "", Split: "00:02.0", Time: "07:03.0"},
		{Lane: 1, Place: "2", Split: "00:04.0", Time: "07:05.0"},
		{Lane: 0, Place: "", Time: "07:09.0"}, // a stray lap the referee never saw
	}}
	pushPrimary(r, nil, &store.FinishLog{Races: map[int]store.RaceResult{1: res}})
	test.Tap(r.rows[1].onAirResultsBtn)
	w := r.onAir.windows[onAirResults]

	heading, cols := resultTable(t, w)
	if heading != "#1 V8" {
		t.Errorf("heading = %q", heading)
	}
	// Info is reader.EntryInfo, as the web results now publish it: the seed
	// and the printed note, and the rowers' names - for the EXH boat here.
	want := [][]string{
		{"Place", "1", "EXH", "2", "SCR", " ", " "},
		{"Lane", "2", "4", "1", "3", " ", " "},
		{"School", "B", "D", "A", "C", " ", " "},
		{"Info", " ", "Smith, Jones", "Seed 3 · B boat", " ", " ", " "},
		{"Split", " ", "00:02.0", "00:04.0", " ", " ", " "},
		{"Time", "07:01.0", "07:03.0", "07:05.0", " ", " ", " "},
	}
	if !reflect.DeepEqual(cols, want) {
		t.Errorf("table =\n%q\nwant\n%q", cols, want)
	}

	// The table is centred under the title: the window is sized for the
	// schedule's widest school, so this race's narrower table has room on
	// both sides.
	centre := w.slot.Objects[0].(*fyne.Container).Objects[0].(*fyne.Container).Objects[1].(*fyne.Container)
	table := centre.Objects[0]
	left := table.Position().X
	right := centre.Size().Width - table.Position().X - table.Size().Width
	if left <= 1 || left-right > 1 || right-left > 1 {
		t.Errorf("results table margins left %v / right %v, want equal and non-zero (centred)", left, right)
	}

	// Sized at session start for the schedule, plus the long-name buffer.
	need, have := w.slot.Objects[0].MinSize(), w.win.Canvas().Size()
	if have.Width+1 < need.Width || have.Height+1 < need.Height {
		t.Errorf("results window %v cuts off its content %v", have, need)
	}
	if have.Height > need.Height+1 {
		t.Errorf("results window %v taller than its six-row content %v", have, need)
	}
	// Sized for the schedule's widest race, not the race on screen.
	if want := r.resultsWindowSize(); have != want {
		t.Errorf("results window %v, want the schedule-sized %v", have, want)
	}
}

// onAirBackground is the fill of the rectangle behind an on-air window's
// content - the colour OBS keys out.
func onAirBackground(w *onAirWindow) color.Color {
	stack, ok := w.win.Content().(*fyne.Container)
	if !ok || len(stack.Objects) == 0 {
		return nil
	}
	rect, ok := stack.Objects[0].(*canvas.Rectangle)
	if !ok {
		return nil
	}
	return rect.FillColor
}

// TestStreamerShowRaceOffOnceRaceIsOver - Show Race is disabled for a race
// that is Pending Approval, Official or Cancelled, and enabled again for one
// to be re-rowed (start cleared). The race already on air is not touched:
// it stays on air, its clock keeps running, and Clear Race stays available.
func TestStreamerShowRaceOffOnceRaceIsOver(t *testing.T) {
	sch := threeRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: startedRec(1, 2), 2: startedRec(2, 9)}}, nil)
	test.Tap(r.rows[1].raceBtn)

	now := time.Now().UTC()
	pending := store.RaceResult{RaceNumber: 1, FirstFinishAt: &now, StoppedAt: &now}
	cancelled := store.RaceResult{RaceNumber: 3, Cancelled: &store.Cancellation{Reason: "Weather"}}
	pushPrimary(r, nil, finishLog(pending, approvedResult(2, "07:01.0"), cancelled))

	clockWin, lanesWin := r.onAir.windows[onAirClock], r.onAir.windows[onAirLanes]
	if clockWin.race != 1 || lanesWin.race != 1 || !r.onAir.clockOn {
		t.Errorf("the race on air was disturbed when it finished: clock %d (running %v), lanes %d",
			clockWin.race, r.onAir.clockOn, lanesWin.race)
	}
	if b := r.rows[1].raceBtn; b.Text != common.ClearRaceButtonText || b.Disabled() {
		t.Errorf("race on air, now Pending Approval: %q disabled %v; want Clear Race, enabled", b.Text, b.Disabled())
	}
	for _, n := range []int{2, 3} {
		if b := r.rows[n].raceBtn; !b.Disabled() {
			t.Errorf("race %d (%s) still offers %q", n, map[int]string{2: "Official", 3: "Cancelled"}[n], b.Text)
		}
	}

	// Cleared off air, the finished race cannot be put back.
	test.Tap(r.rows[1].raceBtn)
	if b := r.rows[1].raceBtn; b.Text != common.ShowRaceButtonText || !b.Disabled() {
		t.Errorf("after Clear, Pending Approval race: %q disabled %v; want Show Race, disabled", b.Text, b.Disabled())
	}

	// A race whose start the ST cleared, to be re-rowed, can go on air.
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, Cleared: []store.ClearedStart{{StartedAt: now, ClearedAt: now}}},
	}}, finishLog())
	if b := r.rows[1].raceBtn; b.Disabled() {
		t.Error("Show Race disabled for a stopped race awaiting a re-row")
	}
}

// TestStreamerClockShowsWinningTime - the line under the running clock: blank
// until the FT's First Finish reaches finish.json, then the winning time it
// implies (the FT's own pre-filled value), following a re-time; the referee's
// winning time once official; blank again for a cancelled race. The clock
// keeps running throughout, and the window never changes size.
func TestStreamerClockShowsWinningTime(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	rec := startedRec(1, 8)
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: rec}}, nil)
	test.Tap(r.rows[1].raceBtn)
	w := r.onAir.windows[onAirClock]
	size := w.win.Canvas().Size()
	line := func() string { return r.onAir.clockWinning.Text }

	if line() != " " {
		t.Errorf("before the first finish: %q, want blank", line())
	}

	at := func(d time.Duration) *time.Time { v := rec.StartedAt.Add(d); return &v }
	first := store.RaceResult{RaceNumber: 1, FirstFinishAt: at(7*time.Minute + 1200*time.Millisecond)}
	pushPrimary(r, nil, finishLog(first))
	if want := fmt.Sprintf(common.OnAirWinningTimeFormat, "07:01.2"); line() != want {
		t.Errorf("after First Finish: %q, want %q", line(), want)
	}
	if !r.onAir.clockOn || !strings.HasPrefix(r.onAir.clockTime.Text, "08:0") {
		t.Errorf("the clock stopped or moved at the first finish: %q running %v", r.onAir.clockTime.Text, r.onAir.clockOn)
	}

	first.FirstFinishAt = at(7*time.Minute + 3500*time.Millisecond) // the FT re-times
	pushPrimary(r, nil, finishLog(first))
	if want := fmt.Sprintf(common.OnAirWinningTimeFormat, "07:03.5"); line() != want {
		t.Errorf("after a re-time: %q, want %q", line(), want)
	}

	official := first
	official.Approved, official.WinningTime = true, "07:03.4" // the referee's edit
	pushPrimary(r, nil, finishLog(official))
	if want := fmt.Sprintf(common.OnAirWinningTimeFormat, "07:03.4"); line() != want {
		t.Errorf("once official: %q, want the referee's %q", line(), want)
	}

	official.Cancelled = &store.Cancellation{Reason: "Weather"}
	pushPrimary(r, nil, finishLog(official))
	if line() != " " {
		t.Errorf("cancelled: %q, want blank", line())
	}

	if got := w.win.Canvas().Size(); got != size {
		t.Errorf("clock window resized from %v to %v by the winning-time line", size, got)
	}
}

// TestStreamerLaneLinesShowStatusAndInfo - "1  School (notes)": the lane's
// status (SCR, EXH) then its Info, in brackets; a boat with neither has none.
func TestStreamerLaneLinesShowStatusAndInfo(t *testing.T) {
	seed := 4
	race := reader.RaceData{RaceNumber: 1, BoatClass: "M-1x", Lanes: map[int]reader.RaceEntry{
		1: {SchoolName: "Robinson", AdditionalInfo: "M-1x"},
		2: {SchoolName: "Oakton", AdditionalInfo: "B"},
		3: {SchoolName: "Madison", AdditionalInfo: "SCRATCHED", Status: reader.StatusScratched},
		4: {SchoolName: "Hylton", AdditionalInfo: "M-JR-1x Exhibition", Status: reader.StatusExhibition, Athletes: "Smith"},
		5: {SchoolName: "Lake Braddock", AdditionalInfo: "4", Seed: &seed},
	}}
	want := []string{
		"1  Robinson",
		"2  Oakton (B)",
		"3  Madison (SCR)",
		"4  Hylton (EXH · M-JR-1x · Smith)",
		"5  Lake Braddock (Seed 4)",
	}
	if got := laneLines(race); !reflect.DeepEqual(got, want) {
		t.Errorf("laneLines =\n%q\nwant\n%q", got, want)
	}
}
