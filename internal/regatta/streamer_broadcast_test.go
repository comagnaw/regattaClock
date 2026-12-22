package regatta

import (
	"fmt"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// broadcastEntries are the Broadcast panel's entries: organiser, regatta,
// date, then the intermission's reason and resume time.
func broadcastEntries(t *testing.T, r *Regatta) (org, regatta, date *widget.Entry, reason *widget.SelectEntry, resume *widget.Entry) {
	t.Helper()
	grid := r.broadcastItem.Detail.(*fyne.Container)
	title, inter := grid.Objects[0].(*widget.Form), grid.Objects[1].(*widget.Form)
	return title.Items[0].Widget.(*widget.Entry), title.Items[1].Widget.(*widget.Entry), title.Items[2].Widget.(*widget.Entry),
		inter.Items[0].Widget.(*widget.SelectEntry), inter.Items[1].Widget.(*widget.Entry)
}

// titleBars is every titled overlay's title bar text.
func titleBars(r *Regatta) []string {
	var out []string
	for _, o := range []*overlayStage{r.onAir.race.overlayStage, r.onAir.results.overlayStage, r.onAir.slides.overlay.overlayStage} {
		out = append(out, o.title.Text)
	}
	return out
}

// titlePage is the Title Overlay's shown lines.
func titlePage(r *Regatta) []string {
	var out []string
	for _, l := range r.onAir.titlePage.lines {
		if l.Visible() {
			out = append(out, l.Text)
		}
	}
	return out
}

// TestBroadcastDefaultsFromHeatSheet - with nothing typed, the title is the
// Heat Sheet's name and date, the intermission a scheduled break with no
// resume time, and the panel heading shows the title bar.
func TestBroadcastDefaultsFromHeatSheet(t *testing.T) {
	sch := twoRaceSchedule() // "Lock Test", 2026-10-02
	r := startedStreamer(t, sch, seedRegatta(t, sch))

	want := "Lock Test - October 2nd, 2026"
	for _, got := range titleBars(r) {
		if got != want {
			t.Errorf("title bar = %q, want %q", got, want)
		}
	}
	if got := titlePage(r); len(got) != 2 || got[0] != "Lock Test" || got[1] != "October 2nd, 2026" {
		t.Errorf("title page = %q, want the name over the date", got)
	}
	if got := r.onAir.slides.overlay.message.Text; got != common.BreakReasonScheduled {
		t.Errorf("break message = %q, want %q", got, common.BreakReasonScheduled)
	}
	if got := r.broadcastItem.Title; got != fmt.Sprintf(common.BroadcastPanelTitleFormat, want) {
		t.Errorf("panel heading = %q", got)
	}
	org, regatta, date, reason, resume := broadcastEntries(t, r)
	if org.Text != "" || regatta.Text != "Lock Test" || date.Text != "October 2nd, 2026" || reason.Text != common.BreakReasonScheduled || resume.Text != "" {
		t.Errorf("entries = %q %q %q %q %q", org.Text, regatta.Text, date.Text, reason.Text, resume.Text)
	}
	if p := r.App.Preferences(); p.String(r.broadcastPref(broadcastRegatta)) != "" || p.String(common.PrefBroadcastOrganiser) != "" {
		t.Error("showing the defaults saved them")
	}
}

// TestBroadcastTypingUpdatesEveryOverlay - each field is drawn as it is
// typed and saved: the organiser for every regatta, the rest per regatta.
func TestBroadcastTypingUpdatesEveryOverlay(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	org, regatta, date, _, _ := broadcastEntries(t, r)

	test.Type(org, "VASRA")
	regatta.SetText("VSRC Day 2 Regatta")
	date.SetText("May 9th, 2026")
	want := "VASRA - VSRC Day 2 Regatta - May 9th, 2026"
	for _, got := range titleBars(r) {
		if got != want {
			t.Errorf("title bar = %q, want %q", got, want)
		}
	}
	if got := titlePage(r); len(got) != 3 || got[0] != "VASRA" || got[1] != "VSRC Day 2 Regatta" || got[2] != "May 9th, 2026" {
		t.Errorf("title page = %q", got)
	}
	if got := r.broadcastItem.Title; got != fmt.Sprintf(common.BroadcastPanelTitleFormat, want) {
		t.Errorf("panel heading = %q", got)
	}

	p := r.App.Preferences()
	if p.String(common.PrefBroadcastOrganiser) != "VASRA" {
		t.Error("organiser not saved for every regatta")
	}
	if p.String(r.broadcastPref(broadcastRegatta)) != "VSRC Day 2 Regatta" || p.String(r.broadcastPref(broadcastDate)) != "May 9th, 2026" {
		t.Error("regatta and date not saved for this regatta")
	}
	if b := r.broadcastSettings(); b.organiser != "VASRA" || b.regatta != "VSRC Day 2 Regatta" {
		t.Errorf("settings read back as %+v", b)
	}

	// Another regatta keeps the organiser but starts from its own Heat Sheet.
	other := *sch
	other.Name, other.Date = "Polar Bear Regatta", "2027-03-01"
	r.schedule = &other
	if b := r.broadcastSettings(); b.organiser != "VASRA" || b.regatta != "Polar Bear Regatta" || b.date != "March 1st, 2027" {
		t.Errorf("another regatta's settings = %+v", b)
	}

	// Emptying a field drops it from the title; it does not fall back.
	r.schedule = sch
	date.SetText("")
	if got := titleBars(r)[0]; got != "VASRA - VSRC Day 2 Regatta" {
		t.Errorf("title bar with the date cleared = %q", got)
	}
}

// TestBroadcastBreakMessage - the reason, then the resume time when it is a
// valid 24-hour time; an invalid time is flagged on the entry and not drawn.
func TestBroadcastBreakMessage(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	_, _, _, reason, resume := broadcastEntries(t, r)
	msg := func() string { return r.onAir.slides.overlay.message.Text }

	resume.SetText("13:37")
	if got := msg(); got != "Scheduled Break - Resuming at 13:37" {
		t.Errorf("message = %q", got)
	}
	reason.SetText(common.BreakReasonWeather)
	resume.SetText("9:05")
	if got := msg(); got != "Weather Delay - Resuming at 09:05" {
		t.Errorf("message = %q", got)
	}
	resume.SetText("1:37 PM")
	if got := msg(); got != common.BreakReasonWeather || resume.Validate() == nil {
		t.Errorf("invalid time: message %q, entry error %v; want the reason alone and a flagged entry", got, resume.Validate())
	}
	resume.SetText("")
	if resume.Validate() != nil {
		t.Error("an empty resume time is flagged")
	}
	reason.SetText("Lightning - all crews off the water")
	if got := msg(); got != "Lightning - all crews off the water" {
		t.Errorf("own reason: message %q", got)
	}
	reason.SetText("")
	if got := msg(); got != "" {
		t.Errorf("no reason: message %q, want none", got)
	}
}

// TestTitleOverlayLayout - the title page has no title bar, sits inside
// graphics safe, and draws a line too long for the safe width smaller.
func TestTitleOverlayLayout(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	o := r.onAir.titlePage
	if o.title != nil || o.titleBar != nil {
		t.Error("the Title Overlay has a title bar")
	}
	o.set([]string{"VASRA", "Virginia Scholastic Rowing Championship Day 2 Regatta", "May 9th, 2026"})
	o.layout.Layout(nil, overlayWindowSize(o.layout.k))
	l, tp, rt, b := o.block.canvasBox(o.layout.k)
	if l < safeLeft || tp != titlePageTop || rt > safeRight || b > safeBottom {
		t.Errorf("title page (%v, %v)-(%v, %v) outside graphics safe", l, tp, rt, b)
	}
	if o.lines[0].TextSize != titlePageSize || o.lines[1].TextSize >= titlePageSize {
		t.Errorf("line sizes %v / %v: want the short line at %v and the long one smaller", o.lines[0].TextSize, o.lines[1].TextSize, titlePageSize)
	}
}

// TestShowClockToggle - Show Clock hides the Race Overlay's clock and
// winning-time line for every race and brings them back; the clock keeps
// running while hidden, Show / Clear Race still work, and a rebuilt race
// tree keeps the toggle's state. Every session starts with it ticked.
func TestShowClockToggle(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	strip := findCheck(t, r, common.ShowClockLabel)
	if !strip.Checked || !r.onAir.race.clock.obj.Visible() {
		t.Fatalf("session start: Show Clock %v, clock visible %v; want both", strip.Checked, r.onAir.race.clock.obj.Visible())
	}

	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: startedRec(1, 2)}}, nil)
	test.Tap(r.rows[1].raceBtn)
	test.Tap(strip)
	if strip.Checked || r.onAir.race.clock.obj.Visible() || !r.onAir.race.lanes.obj.Visible() {
		t.Errorf("unticked: clock visible %v, lanes visible %v; want the clock alone hidden",
			r.onAir.race.clock.obj.Visible(), r.onAir.race.lanes.obj.Visible())
	}
	if !r.onAir.clockOn || r.onAir.windows[onAirRace].race != 1 {
		t.Error("hiding the clock stopped it or took the race off air")
	}

	// It holds across races and a rebuilt race tree.
	test.Tap(r.rows[1].raceBtn)
	test.Tap(r.rows[2].raceBtn)
	r.showRaceTree()
	strip = findCheck(t, r, common.ShowClockLabel)
	if strip.Checked || r.onAir.race.clock.obj.Visible() {
		t.Errorf("after another race and a rebuilt tree: Show Clock %v, clock visible %v; want still hidden",
			strip.Checked, r.onAir.race.clock.obj.Visible())
	}

	test.Tap(strip)
	if !r.onAir.race.clock.obj.Visible() || r.onAir.clockTime.Text != "00:00.0" {
		t.Errorf("ticked again: clock visible %v showing %q; want race 2 waiting at zero", r.onAir.race.clock.obj.Visible(), r.onAir.clockTime.Text)
	}
}

// findCheck finds the race tree's check box labelled label.
func findCheck(t *testing.T, r *Regatta, label string) *widget.Check {
	t.Helper()
	var found *widget.Check
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch v := o.(type) {
		case *widget.Check:
			if v.Text == label {
				found = v
			}
		case *fyne.Container:
			for _, c := range v.Objects {
				walk(c)
			}
		}
	}
	walk(r.window.Content())
	if found == nil {
		t.Fatalf("no %q check on the race tree", label)
	}
	return found
}

// TestStreamerWinningTimeFollowsClear - the PFT's Clear stamps ClearedAt on
// the run in finish.json; the Streamer blanks the winning time it derived
// from that run, keeps the clock running, and shows the next First Finish's
// time once the FT records it. An official result keeps its referee time.
func TestStreamerWinningTimeFollowsClear(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedStreamer(t, sch, seedRegatta(t, sch))
	rec := startedRec(1, 8)
	pushPrimary(r, &store.StartLog{Races: map[int]store.StartRecord{1: rec}}, nil)
	test.Tap(r.rows[1].raceBtn)
	line := func() string { return r.onAir.clockWinning.Text }
	at := func(d time.Duration) *time.Time { v := rec.StartedAt.Add(d); return &v }

	run := store.RaceResult{RaceNumber: 1, FirstFinishAt: at(7*time.Minute + 1200*time.Millisecond), StoppedAt: at(8 * time.Minute)}
	pushPrimary(r, nil, finishLog(run))
	if want := fmt.Sprintf(common.OnAirWinningTimeFormat, "07:01.2"); line() != want {
		t.Fatalf("before Clear: %q, want %q", line(), want)
	}

	cleared := run
	cleared.ClearedAt = at(8*time.Minute + 30*time.Second)
	pushPrimary(r, nil, finishLog(cleared))
	if line() != " " {
		t.Errorf("after the PFT's Clear: %q, want blank", line())
	}
	if !r.onAir.clockOn {
		t.Error("Clear stopped the Streamer's clock")
	}

	retimed := store.RaceResult{RaceNumber: 1, FirstFinishAt: at(7*time.Minute + 2500*time.Millisecond)}
	pushPrimary(r, nil, finishLog(retimed))
	if want := fmt.Sprintf(common.OnAirWinningTimeFormat, "07:02.5"); line() != want {
		t.Errorf("after the next First Finish: %q, want %q", line(), want)
	}

	official := run
	official.Approved, official.WinningTime = true, "07:01.0"
	official.ClearedAt = at(9 * time.Minute)
	pushPrimary(r, nil, finishLog(official))
	if want := fmt.Sprintf(common.OnAirWinningTimeFormat, "07:01.0"); line() != want {
		t.Errorf("cleared but still official: %q, want the referee's %q", line(), want)
	}
}
