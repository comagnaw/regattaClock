package regatta

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/clock"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/nativewin"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/timesync"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Streamer (STM) persona's on-air windows (docs/features/personas/new/
// streamer.md). Three windows - wall clock, lane assignments, results - that
// OBS captures as Window Capture sources. Each shows either nothing or the
// race the STM picked from the race tree; only an STM action changes which,
// and putting a race on air opens the window if it is not already on screen.
// The picked race's data stays live.

// onAirKind names one of the three on-air windows.
type onAirKind int

const (
	onAirClock onAirKind = iota
	onAirLanes
	onAirResults
	onAirCount
)

// onAirTick - how often the wall clock repaints, as the race clock does.
const onAirTick = 100 * time.Millisecond

// onAirWindow is one on-air window and what it is showing.
type onAirWindow struct {
	kind    onAirKind
	name    string // "Wall Clock", ... - the title suffix and the switch-dialog name
	win     fyne.Window
	slot    *fyne.Container // the content: empty when blank
	race    int             // 0 when blank
	print   string          // fingerprint of what is drawn, so an unchanged reload is not redrawn
	held    bool            // the race's data went away; the window holds its last content
	visible bool            // on screen: opened by a race-tree button, hidden by its close button
	placed  bool            // moved to its stacking spot; after that it stays wherever the STM puts it
}

// streamer is the STM session's on-air state. Everything but the clock fields
// guarded by mu is touched only on the UI goroutine.
type streamer struct {
	windows [onAirCount]*onAirWindow

	clockTime    *canvas.Text
	clockWinning *canvas.Text // "Winning Time ..." under the clock; " " until the first finish
	slides       *slideshow   // the Results Slideshow window, apart from windows[]

	// mu guards the clock's base, running flag and generation, which the
	// ticker goroutine reads.
	mu         sync.Mutex
	clockBase  time.Time // the race's true start (NTP-corrected)
	clockOn    bool
	clockGen   int // bumped on every retarget/stop, so a late tick is dropped
	stopTicker chan struct{}
	tickerDone chan struct{}
	stopOnce   sync.Once
}

// onAirBannerWidget - the race-tree caution strip that explains a held
// on-air window. It has no Dismiss: it hides by itself once the STM clears or
// switches the held window.
func (r *Regatta) onAirBannerWidget() fyne.CanvasObject {
	r.onAirBannerLabel = text.Wrapping(common.EmptyString)
	r.onAirBanner = bannerRoot(r.onAirBannerLabel)
	r.updateOnAirBanner()
	return r.onAirBanner
}

// openOnAirWindows creates the three on-air windows, blank and hidden, and
// starts the wall clock's ticker. Called once per Streamer session, before
// the race tree. Nothing is shown until the STM puts a race on air, so the
// race tree stays in front at startup.
func (r *Regatta) openOnAirWindows() {
	if r.onAir != nil {
		return
	}
	s := &streamer{
		clockTime:    text.OnAirClock(common.EmptyString),
		clockWinning: text.OnAirLineCenter(" "),
		stopTicker:   make(chan struct{}),
		tickerDone:   make(chan struct{}),
	}
	s.clockTime.Color = uitheme.White
	s.clockWinning.Color = uitheme.White

	// On-air window sizes are fixed, so an OBS crop and scale stay valid, and
	// measured from the schedule. The clock is as wide as the lanes window.
	lanes := r.lanesWindowSize()
	s.windows[onAirClock] = r.newOnAirWindow(onAirClock, common.OnAirClockTitle, r.clockWindowSize(lanes.Width))
	s.windows[onAirLanes] = r.newOnAirWindow(onAirLanes, common.OnAirLanesTitle, lanes)
	s.windows[onAirResults] = r.newOnAirWindow(onAirResults, common.OnAirResultsTitle, r.resultsWindowSize())

	r.onAir = s
	s.slides = r.newSlideshow()
	go s.runTicker()
	applog.Info("on-air windows opened", "component", "streamer")
}

// newOnAirWindow builds one on-air window, not yet shown: a fixed, unique
// title; a fixed size; no padding, so the background reaches every edge. Its
// close button hides it, keeping what it shows. The window is only closed with
// the session (closeOnAirWindows) or when the app quits. Updates only swap its
// content.
func (r *Regatta) newOnAirWindow(kind onAirKind, name string, size fyne.Size) *onAirWindow {
	w := r.App.NewWindow(fmt.Sprintf(common.WindowTitleFormat, common.AppTitle, name))
	slot := container.NewStack()
	w.SetContent(container.NewStack(canvas.NewRectangle(uitheme.OnAirKey), slot))
	w.SetPadded(false)
	w.SetFixedSize(true)
	w.Resize(size)
	ow := &onAirWindow{kind: kind, name: name, win: w, slot: slot}
	w.SetCloseIntercept(func() { r.hideOnAirWindow(ow) })
	return ow
}

// showOnAirWindow brings an on-air window up if it is not on screen, in front
// of the race tree while the race tree keeps the keyboard, where the STM keeps
// working. The first time, it goes to its stacking spot (placeOnAirWindow);
// after that it reopens wherever it was last. A window already on screen is
// left where it is: its content is refreshed in place.
func (r *Regatta) showOnAirWindow(w *onAirWindow) {
	if w.visible {
		return
	}
	w.visible = true
	w.win.Show()
	if !w.placed {
		w.placed = true
		r.placeOnAirWindow(w)
	}
	r.window.RequestFocus()
	nativewin.Raise(nativeHandle(w.win))
	applog.Info("on-air window shown", "component", "streamer", "window", w.name)
}

// placeOnAirWindow moves an on-air window to its spot in a stack down the
// left edge of the race tree's monitor, from the top of its work area: the
// Wall Clock, then Lane Assignments, then Results, each frame touching the
// one above. Every window has its spot whichever are open, so they never
// shuffle. A stack taller than the screen keeps the last window on screen,
// overlapping the one above. The Results Slideshow takes the Results
// window's spot: the two are used at different times.
func (r *Regatta) placeOnAirWindow(w *onAirWindow) {
	spot := min(w.kind, onAirResults)
	var above float32
	for _, o := range r.onAir.windows[:spot] {
		above += o.win.Canvas().Size().Height
	}
	nativewin.Stack(nativeHandle(r.window), nativeHandle(w.win), above, w.win.Canvas().Size().Height, int(spot))
}

// nativeHandle is a window's native handle (an NSWindow on macOS, an HWND on
// Windows), or 0 where there is none - another platform, a window not yet
// shown, or Fyne's test driver.
func nativeHandle(w fyne.Window) uintptr {
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return 0
	}
	var h uintptr
	nw.RunNative(func(ctx any) {
		switch c := ctx.(type) {
		case driver.MacWindowContext:
			h = c.NSWindow
		case driver.WindowsWindowContext:
			h = c.HWND
		}
	})
	return h
}

// hideOnAirWindow is the on-air window's own close button: it hides the
// window, keeping it and the race it shows. The next race-tree button for
// that window brings it back.
func (r *Regatta) hideOnAirWindow(w *onAirWindow) {
	if !w.visible {
		return
	}
	w.visible = false
	w.win.Hide()
	applog.Info("on-air window hidden", "component", "streamer", "window", w.name)
}

// closeOnAirWindows stops the ticker and closes the on-air windows. Called
// when the STM switches persona. A programmatic Close bypasses the close
// intercept.
func (r *Regatta) closeOnAirWindows() {
	s := r.onAir
	if s == nil {
		return
	}
	s.haltTicker()
	s.slides.on = false
	s.slides.haltRunner()
	s.slides.win.win.Close()
	for _, w := range s.windows {
		w.win.Close()
	}
	r.onAir = nil
	r.slideshowBtn = nil
	r.onAirBanner = nil
	r.onAirBannerLabel = nil
	applog.Info("on-air windows closed", "component", "streamer")
}

// toggleOnAir is a race-tree on-air button, for one window (Results) or for
// windows that always show the same race (the Wall Clock and Lane
// Assignments, by Show / Clear Race). Pressed on the race they are showing,
// it blanks them. Pressed on another race while they show one, it asks once
// (parented to the race tree, never to an on-air window); Cancel leaves them
// as they were.
func (r *Regatta) toggleOnAir(n int, kinds ...onAirKind) {
	if r.onAir == nil || len(kinds) == 0 {
		return
	}
	w := r.onAir.windows[kinds[0]]
	switch {
	case w.race == n:
		r.setOnAir(0, kinds...)
	case w.race != 0:
		msg := fmt.Sprintf(common.OnAirSwitchFormat, w.name, w.race, n)
		if len(kinds) > 1 {
			msg = fmt.Sprintf(common.OnAirRaceSwitchFormat, w.race, n)
		}
		d := dialog.NewConfirm(common.OnAirSwitchTitle, msg, func(yes bool) {
			if yes {
				r.setOnAir(n, kinds...)
			}
		}, r.window)
		d.SetConfirmText(common.OnAirSwitchConfirmText)
		d.SetDismissText(common.CancelButtonText)
		d.Show()
	default:
		r.setOnAir(n, kinds...)
	}
}

// setOnAir points each of the windows kinds at race n and draws it, opening
// the window if it is not on screen; n of 0 blanks them and leaves them open.
func (r *Regatta) setOnAir(n int, kinds ...onAirKind) {
	for _, kind := range kinds {
		w := r.onAir.windows[kind]
		applog.Info("on-air window changed", "component", "streamer", "window", w.name, "from", w.race, "to", n)
		w.race = n
		w.print = common.EmptyString
		w.held = false
		if n == 0 {
			if kind == onAirClock {
				r.onAir.stopClock()
			}
			w.slot.RemoveAll()
			w.slot.Refresh()
		} else {
			r.renderOnAir(w)
			r.showOnAirWindow(w)
		}
	}
	for _, row := range r.rows {
		r.refreshStreamerRow(row)
	}
	r.updateOnAirBanner()
}

// refreshOnAir redraws every on-air window that is showing a race, from the
// current schedule and primary-team logs. Called whenever those change. It
// never changes which race a window shows.
func (r *Regatta) refreshOnAir() {
	if r.onAir == nil {
		return
	}
	for _, w := range r.onAir.windows {
		if w.race != 0 {
			r.renderOnAir(w)
		}
	}
	r.updateOnAirBanner()
	r.refreshSlideshowButton()
}

func (r *Regatta) renderOnAir(w *onAirWindow) {
	switch w.kind {
	case onAirClock:
		r.renderClock(w)
	case onAirLanes:
		r.renderLanes(w)
	case onAirResults:
		r.renderResults(w)
	}
}

// renderClock tracks the race's recorded start. Until the ST records it - the
// STM puts the race up while the crews are on the line - the clock waits at
// zero, and it starts by itself when the start arrives. A corrected start
// moves it live; a start the ST cleared puts it back to zero to wait again.
func (r *Regatta) renderClock(w *onAirWindow) {
	s := r.onAir
	r.renderWinningTime(w.race)
	if len(w.slot.Objects) == 0 {
		w.slot.Add(clockFace(s.clockTime, s.clockWinning))
		// Without this, a window already on screen never repaints the face
		// it just gained: later ticks refresh only the time text.
		w.slot.Refresh()
	}
	growOnAirWindow(w, w.slot.Objects[0])

	rec := r.primaryStart(w.race)
	if !store.CanTrackWallClock(rec) {
		s.stopClock()
		if zero := clock.FormatElapsed(0); s.clockTime.Text != zero {
			s.clockTime.Text = zero
			s.clockTime.Refresh()
		}
		return
	}
	base := rec.Clock.Corrected(*rec.StartedAt)
	if s.setClock(base) {
		// A new or moved start: paint now rather than up to a tick later.
		s.clockTime.Text = clock.FormatElapsed(trueNow().Sub(base))
		s.clockTime.Refresh()
	}
}

// renderWinningTime sets the line under the running clock. Once the race is
// official it is the referee's winning time. Before that it is the time the
// FT's First Finish press implies - the FT's own pre-filled value
// (clock.WinningTimeFrom), live as soon as finish.json carries it - so viewers
// see the winner's time while the clock runs on for the boats behind. Blank
// (its height kept) until the first finish, for a cancelled race, or when the
// start is too bad to derive from.
func (r *Regatta) renderWinningTime(n int) {
	res := r.primaryResult(n)
	shown := " "
	switch {
	case res.Cancelled != nil:
	case store.HasOfficialResult(res) && res.WinningTime != common.EmptyString:
		shown = fmt.Sprintf(common.OnAirWinningTimeFormat, res.WinningTime)
	default:
		if wt, ok := clock.WinningTimeFrom(r.primaryStart(n), res); ok {
			shown = fmt.Sprintf(common.OnAirWinningTimeFormat, clock.FormatWinningTime(wt))
		}
	}
	if w := r.onAir.clockWinning; w.Text != shown {
		w.Text = shown
		w.Refresh()
	}
}

// clockFace lays out the wall clock: the running time - the race title is on
// the Lane Assignments window, which always shows the same race - over the
// winning-time line, whose space is kept while it is blank so the window
// never changes size; centred, with a small margin all round.
func clockFace(elapsed, winning *canvas.Text) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(onAirMargin, onAirMargin, onAirMargin, onAirMargin),
		container.NewCenter(container.NewVBox(elapsed, winning)))
}

// clockWindowSize is the wall clock window: as wide as the lanes window
// (width), or wider if the clock face needs it, and as tall as the face.
func (r *Regatta) clockWindowSize(width float32) fyne.Size {
	size := clockFace(text.OnAirClock(onAirTimeSample),
		text.OnAirLineCenter(fmt.Sprintf(common.OnAirWinningTimeFormat, onAirTimeSample))).MinSize()
	return fyne.NewSize(max(width, size.Width), size.Height)
}

// renderLanes shows the race's lane assignments. A race that left the
// schedule holds its last lanes.
func (r *Regatta) renderLanes(w *onAirWindow) {
	race, ok := r.raceByNumber(w.race)
	if !ok {
		w.held = true
		return
	}
	w.held = false
	lines := laneLines(race)
	print := race.RaceTitle() + "\n" + strings.Join(lines, "\n")
	if print == w.print {
		return
	}
	w.print = print

	body := lanesBody(race.RaceTitle(), lines)
	w.slot.RemoveAll()
	w.slot.Add(body)
	w.slot.Refresh()
	growOnAirWindow(w, body)
}

// onAirLaneRows - the lane rows the lanes window always lays out: a full
// six-lane race. Lanes are listed from the top, and a race with fewer lanes
// leaves the rows below empty, so every race fills the same box.
const onAirLaneRows = 6

// onAirLanesTitleIndent - the four spaces that indent the lanes window's
// title past the lane numbers, so the title stands apart from the rows
// without being centred far from them.
const onAirLanesTitleIndent = "    "

// lanesBody lays out the lanes window's content as the old lane-image PNGs
// did: the race title in the same type as the lane rows, indented four
// spaces, a blank line, then the rows, left-aligned and top-aligned, padded
// to onAirLaneRows rows, with a small margin all round. The indent and the
// blank line are what set the title apart.
func lanesBody(title string, lines []string) fyne.CanvasObject {
	heading := text.OnAirLine(onAirLanesTitleIndent + title)
	heading.Color = uitheme.White
	body := container.NewVBox(heading, text.OnAirLine(" ")) // " ": the blank line keeps its height
	for i := 0; i < max(len(lines), onAirLaneRows); i++ {
		l := " " // an empty row keeps its height
		if i < len(lines) {
			l = lines[i]
		}
		t := text.OnAirLine(l)
		t.Color = uitheme.White
		body.Add(t)
	}
	return container.New(layout.NewCustomPaddedLayout(onAirMargin, onAirMargin, onAirMargin, onAirMargin), body)
}

// lanesWindowSize is the lanes window that fits every race on the schedule:
// the widest title and the widest lane line, over a full six rows, plus
// onAirLanesWidthBuffer of spare width for long school names.
func (r *Regatta) lanesWindowSize() fyne.Size {
	title, line := common.EmptyString, common.EmptyString
	wider := func(a, b string, size float32) string {
		style := fyne.TextStyle{Bold: true}
		if fyne.MeasureText(b, size, style).Width > fyne.MeasureText(a, size, style).Width {
			return b
		}
		return a
	}
	for _, race := range r.RegattaData.Races {
		if !race.HasBoats() {
			continue
		}
		title = wider(title, race.RaceTitle(), text.OnAirLine("").TextSize)
		for _, l := range laneLines(race) {
			line = wider(line, l, text.OnAirLine("").TextSize)
		}
	}
	size := lanesBody(title, []string{line}).MinSize()
	return fyne.NewSize(size.Width+onAirLanesWidthBuffer, size.Height)
}

// laneLines is the race's lanes in order, "1  Robinson", skipping a lane
// with no school. In brackets after the school: the lane's status (SCR, EXH)
// - this window has no place column, so a scratch must not look like a boat
// racing - then its Info (reader.EntryInfo), as the web results show it.
func laneLines(race reader.RaceData) []string {
	var lines []string
	for lane, e := range race.OrderedLanes() {
		if e.SchoolName == common.EmptyString {
			continue
		}
		line := fmt.Sprintf(common.OnAirLaneFormat, lane, e.SchoolName)
		var notes []string
		if e.Status != reader.StatusOK {
			notes = append(notes, string(e.Status))
		}
		if info := reader.EntryInfo(race.BoatClass, e); info != common.EmptyString {
			notes = append(notes, info)
		}
		if len(notes) > 0 {
			line += fmt.Sprintf(common.OnAirLaneNoteFormat, strings.Join(notes, reader.QualifierSeparator))
		}
		lines = append(lines, line)
	}
	return lines
}

// renderResults shows the race's approved result laid out like the web
// results page (streamer_results.go). A result that is no longer approved (or
// a race that left the schedule) holds the last approved version.
func (r *Regatta) renderResults(w *onAirWindow) {
	pr, ok := r.primaryPublishable(w.race)
	if !ok {
		w.held = true
		return
	}
	w.held = false
	if print := pr.Title + "\n" + pr.Revision; print == w.print {
		return
	} else {
		w.print = print
	}

	body := resultsBody(onAirResultsTitle(pr), onAirResultRows(pr))
	w.slot.RemoveAll()
	w.slot.Add(body)
	w.slot.Refresh()
	growOnAirWindow(w, body)
}

// growOnAirWindow widens or heightens an on-air window whose new content no
// longer fits. Windows are sized for the schedule when the session starts, so
// this only happens after a schedule change brings longer text; it never
// shrinks a window, which would move the OBS crop.
func growOnAirWindow(w *onAirWindow, body fyne.CanvasObject) {
	need, have := body.MinSize(), w.win.Canvas().Size()
	if need.Width > have.Width || need.Height > have.Height {
		w.win.Resize(fyne.NewSize(max(need.Width, have.Width), max(need.Height, have.Height)))
	}
}

// refreshStreamerRow sets a row's two on-air buttons: "Clear ..." on the
// race its windows show, otherwise "Show ...", enabled when the race has
// what that window needs. Clear is always enabled, so the STM can take a held
// window off air.
func (r *Regatta) refreshStreamerRow(row *raceRow) {
	if row.raceBtn == nil {
		return
	}
	n := row.raceNumber
	shown := func(kind onAirKind) bool { return r.onAir != nil && r.onAir.windows[kind].race == n }

	// Show Race needs lanes and a race still to finish: before the start the
	// clock waits at zero, and once the race is Pending Approval, Official or
	// Cancelled it is over and stays off the stream. The race already on air
	// keeps Clear Race whatever its state (setOnAirButton), so finishing never
	// takes it off air or strands it there.
	race, _ := r.raceByNumber(n)
	setOnAirButton(row.raceBtn, shown(onAirLanes), common.ClearRaceButtonText, common.ShowRaceButtonText,
		race.HasBoats() && store.NotFinished(r.primaryStart(n), r.primaryResult(n)))
	_, approved := r.primaryPublishable(n)
	setOnAirButton(row.onAirResultsBtn, shown(onAirResults), common.ClearResultsButtonText, common.ShowResultsButtonText,
		approved)
}

func setOnAirButton(b *widget.Button, shown bool, clearText, showText string, canShow bool) {
	if shown {
		b.SetText(clearText)
		b.Importance = widget.HighImportance // marks the race on air
		b.Enable()
		b.Refresh()
		return
	}
	b.SetText(showText)
	b.Importance = widget.MediumImportance
	setEnabled(b, canShow)
	b.Refresh()
}

// updateOnAirBanner shows why any on-air window is holding, or hides the strip.
func (r *Regatta) updateOnAirBanner() {
	if r.onAirBanner == nil || r.onAir == nil {
		return
	}
	var msgs []string
	for _, w := range r.onAir.windows {
		if !w.held {
			continue
		}
		switch w.kind {
		case onAirLanes:
			msgs = append(msgs, fmt.Sprintf(common.OnAirLanesMissingFormat, w.race))
		case onAirResults:
			msgs = append(msgs, fmt.Sprintf(common.OnAirResultsHeldFormat, w.race))
		}
	}
	if len(msgs) == 0 {
		r.onAirBanner.Hide()
		return
	}
	r.onAirBannerLabel.SetText(strings.Join(msgs, "\n"))
	r.onAirBanner.Show()
}

// primaryStart - race n's start in the primary team's mirrored start.json.
func (r *Regatta) primaryStart(n int) store.StartRecord {
	if tt := r.teamLogs[persona.TeamPrimary]; tt != nil && tt.start != nil {
		return tt.start.Races[n]
	}
	return store.StartRecord{}
}

// primaryResult - race n's result in the primary team's mirrored finish.json.
func (r *Regatta) primaryResult(n int) store.RaceResult {
	if tt := r.teamLogs[persona.TeamPrimary]; tt != nil && tt.finish != nil {
		return tt.finish.Races[n]
	}
	return store.RaceResult{}
}

// trueNow is this machine's NTP-corrected now, matching how a start record's
// time is corrected with the start timer's own offset.
func trueNow() time.Time { return timesync.Ref().Corrected(time.Now()) }

// setClock starts the clock from base, or moves it there. It reports whether
// anything changed.
func (s *streamer) setClock(base time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clockOn && s.clockBase.Equal(base) {
		return false
	}
	s.clockBase = base
	s.clockOn = true
	s.clockGen++
	return true
}

// stopClock stops the clock where it is: the window keeps its last time.
func (s *streamer) stopClock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clockOn {
		s.clockOn = false
		s.clockGen++
	}
}

// clockNow returns the running clock's text and generation, or ok false when
// it is stopped.
func (s *streamer) clockNow() (shown string, gen int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.clockOn {
		return common.EmptyString, s.clockGen, false
	}
	return clock.FormatElapsed(trueNow().Sub(s.clockBase)), s.clockGen, true
}

// runTicker repaints the wall clock every onAirTick while it runs. It lives
// for the whole session and does nothing while the clock is stopped, so
// starting and stopping the clock never races a goroutine's start or exit.
func (s *streamer) runTicker() {
	defer close(s.tickerDone)
	t := time.NewTicker(onAirTick)
	defer t.Stop()
	last := common.EmptyString
	for {
		select {
		case <-s.stopTicker:
			return
		case <-t.C:
			last = s.tick(last)
		}
	}
}

// tick repaints the clock if its text has changed since last, and returns
// the text now due. The repaint is dropped if the clock was stopped or moved
// in the meantime.
func (s *streamer) tick(last string) string {
	shown, gen, ok := s.clockNow()
	if !ok || shown == last {
		return last
	}
	fyne.Do(func() {
		s.mu.Lock()
		current := s.clockOn && s.clockGen == gen
		s.mu.Unlock()
		if current {
			s.clockTime.Text = shown
			s.clockTime.Refresh()
		}
	})
	return shown
}

// haltTicker stops the ticker goroutine and waits for it. Safe to call more
// than once.
func (s *streamer) haltTicker() {
	s.stopOnce.Do(func() {
		close(s.stopTicker)
		<-s.tickerDone
	})
}

// fitWindowWidth widens the main window to its content's minimum width when
// the content needs more than it has. It never narrows the window.
func (r *Regatta) fitWindowWidth() {
	need := r.window.Content().MinSize().Width
	if size := r.window.Canvas().Size(); need > size.Width {
		r.window.Resize(fyne.NewSize(need, size.Height))
	}
}
