package regatta

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/clock"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/timesync"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Streamer (STM) persona's on-air windows (docs/features/personas/new/
// streamer.md). Three windows - wall clock, lane assignments, results - that
// OBS captures as Window Capture sources. The STM shows or hides each one from
// a bar at the top of the race tree; hiding keeps the window and what it
// shows. Each shows either nothing or the race the STM picked from the race
// tree; only an STM action changes which. The picked race's data stays live.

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
	visible bool            // on screen; toggled from the race tree's on-air bar
}

// streamer is the STM session's on-air state. Everything but the clock fields
// guarded by mu is touched only on the UI goroutine.
type streamer struct {
	windows [onAirCount]*onAirWindow

	clockTitle *canvas.Text
	clockTime  *canvas.Text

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
// the race tree (whose on-air bar reads them). Nothing is shown until the STM
// asks, so the race tree stays in front at startup.
func (r *Regatta) openOnAirWindows() {
	if r.onAir != nil {
		return
	}
	s := &streamer{
		clockTitle: text.OnAirHeading(common.EmptyString),
		clockTime:  text.OnAirClock(common.EmptyString),
		stopTicker: make(chan struct{}),
		tickerDone: make(chan struct{}),
	}
	s.clockTitle.Color = uitheme.White
	s.clockTime.Color = uitheme.White

	s.windows[onAirClock] = r.newOnAirWindow(onAirClock, common.OnAirClockTitle,
		fyne.NewSize(onAirClockWidth, onAirClockHeight))
	s.windows[onAirLanes] = r.newOnAirWindow(onAirLanes, common.OnAirLanesTitle, r.lanesWindowSize())
	s.windows[onAirResults] = r.newOnAirWindow(onAirResults, common.OnAirResultsTitle,
		fyne.NewSize(clock.ApprovalWinWidth, clock.ApprovalWinHeight))

	r.onAir = s
	go s.runTicker()
	applog.Info("on-air windows opened", "component", "streamer")
}

// newOnAirWindow builds one on-air window, not yet shown: a fixed, unique
// title; a fixed size; no padding, so the background reaches every edge. Its
// close button hides it, the same as the race tree's Hide button, so what it
// shows is kept for the next Show. The window is only closed with the session
// (closeOnAirWindows) or when the app quits. Updates only swap its content.
func (r *Regatta) newOnAirWindow(kind onAirKind, name string, size fyne.Size) *onAirWindow {
	w := r.App.NewWindow(fmt.Sprintf(common.WindowTitleFormat, common.AppTitle, name))
	slot := container.NewStack()
	w.SetContent(container.NewStack(canvas.NewRectangle(uitheme.BrandNavy), slot))
	w.SetPadded(false)
	w.SetFixedSize(true)
	w.Resize(size)
	ow := &onAirWindow{kind: kind, name: name, win: w, slot: slot}
	w.SetCloseIntercept(func() { r.setOnAirVisible(kind, false) })
	return ow
}

// onAirBarWidget - the race-tree bar of Show/Hide buttons, one per on-air
// window. Rebuilt with the tree; its labels follow each window's visibility.
func (r *Regatta) onAirBarWidget() fyne.CanvasObject {
	bar := container.NewHBox()
	for k := onAirKind(0); k < onAirCount; k++ {
		kind := k
		r.onAirBarBtns[kind] = widget.NewButton(common.EmptyString, func() {
			r.setOnAirVisible(kind, !r.onAir.windows[kind].visible)
		})
		bar.Add(r.onAirBarBtns[kind])
	}
	r.refreshOnAirBar()
	return container.New(layout.NewCustomPaddedLayout(viewMargin/2, viewMargin/2, viewMargin, viewMargin), bar)
}

// setOnAirVisible shows or hides one on-air window. Showing brings it up, then
// hands focus back to the race tree, where the STM keeps working.
func (r *Regatta) setOnAirVisible(kind onAirKind, show bool) {
	if r.onAir == nil {
		return
	}
	w := r.onAir.windows[kind]
	if w.visible == show {
		return
	}
	w.visible = show
	if show {
		w.win.Show()
		r.window.RequestFocus()
	} else {
		w.win.Hide()
	}
	applog.Info("on-air window visibility", "component", "streamer", "window", w.name, "visible", show)
	r.refreshOnAirBar()
}

func (r *Regatta) refreshOnAirBar() {
	if r.onAir == nil {
		return
	}
	for k, b := range r.onAirBarBtns {
		if b == nil {
			continue
		}
		w := r.onAir.windows[k]
		if w.visible {
			b.SetText(fmt.Sprintf(common.OnAirHideFormat, w.name))
			b.Importance = widget.HighImportance
		} else {
			b.SetText(fmt.Sprintf(common.OnAirShowFormat, w.name))
			b.Importance = widget.MediumImportance
		}
		b.Refresh()
	}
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
	for _, w := range s.windows {
		w.win.Close()
	}
	r.onAir = nil
	r.onAirBarBtns = [onAirCount]*widget.Button{}
	r.onAirBanner = nil
	r.onAirBannerLabel = nil
	applog.Info("on-air windows closed", "component", "streamer")
}

// toggleOnAir is a race-tree on-air button. Pressed on the race a window is
// showing, it blanks the window. Pressed on another race while the window
// shows one, it asks first (parented to the race tree, never to the on-air
// window); Cancel leaves the window as it was.
func (r *Regatta) toggleOnAir(kind onAirKind, n int) {
	if r.onAir == nil {
		return
	}
	w := r.onAir.windows[kind]
	switch {
	case w.race == n:
		r.setOnAir(kind, 0)
	case w.race != 0:
		msg := fmt.Sprintf(common.OnAirSwitchFormat, w.name, w.race, n)
		d := dialog.NewConfirm(common.OnAirSwitchTitle, msg, func(yes bool) {
			if yes {
				r.setOnAir(kind, n)
			}
		}, r.window)
		d.SetConfirmText(common.OnAirSwitchConfirmText)
		d.SetDismissText(common.CancelButtonText)
		d.Show()
	default:
		r.setOnAir(kind, n)
	}
}

// setOnAir points window kind at race n (0 blanks it) and draws it.
func (r *Regatta) setOnAir(kind onAirKind, n int) {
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

// renderClock tracks the race's recorded start. A corrected start moves the
// clock live. A start the ST cleared holds the clock on its last time; the
// race tree says so.
func (r *Regatta) renderClock(w *onAirWindow) {
	s := r.onAir
	if race, ok := r.raceByNumber(w.race); ok {
		s.clockTitle.Text = race.RaceTitle()
		s.clockTitle.Refresh()
	}
	if len(w.slot.Objects) == 0 {
		w.slot.Add(container.NewCenter(container.NewVBox(s.clockTitle, s.clockTime)))
	}

	rec := r.primaryStart(w.race)
	if !store.CanTrackWallClock(rec) {
		w.held = true
		s.stopClock()
		return
	}
	w.held = false
	base := rec.Clock.Corrected(*rec.StartedAt)
	if s.setClock(base) {
		// A new or moved start: paint now rather than up to a tick later.
		s.clockTime.Text = clock.FormatElapsed(trueNow().Sub(base))
		s.clockTime.Refresh()
	}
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

	// The window is sized for the schedule's longest title and school when
	// the session starts; a later schedule change can only grow it, so the
	// OBS crop is disturbed only when text would otherwise be cut off.
	need, have := body.MinSize(), w.win.Canvas().Size()
	if need.Width > have.Width || need.Height > have.Height {
		w.win.Resize(fyne.NewSize(max(need.Width, have.Width), max(need.Height, have.Height)))
	}
}

// onAirLaneRows - the lane rows the lanes window always lays out: a full
// six-lane race. Lanes are listed from the top, and a race with fewer lanes
// leaves the rows below empty, so every race fills the same box.
const onAirLaneRows = 6

// lanesBody lays out the lanes window's content: the race title directly over
// the lane rows, top-aligned, padded to onAirLaneRows rows, with a small
// margin all round.
func lanesBody(title string, lines []string) fyne.CanvasObject {
	heading := text.OnAirHeading(title)
	heading.Color = uitheme.White
	body := container.NewVBox(heading)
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
		title = wider(title, race.RaceTitle(), text.OnAirHeading("").TextSize)
		for _, l := range laneLines(race) {
			line = wider(line, l, text.OnAirLine("").TextSize)
		}
	}
	size := lanesBody(title, []string{line}).MinSize()
	return fyne.NewSize(size.Width+onAirLanesWidthBuffer, size.Height)
}

// laneLines is the race's lanes in order, skipping a lane with no school and
// marking a scratched lane rather than showing it as racing.
func laneLines(race reader.RaceData) []string {
	var lines []string
	for lane, e := range race.OrderedLanes() {
		if e.SchoolName == common.EmptyString {
			continue
		}
		line := fmt.Sprintf(common.OnAirLaneFormat, lane, e.SchoolName)
		if e.Status == reader.StatusScratched {
			line += fmt.Sprintf(common.OnAirScratchedFormat, reader.StatusScratched)
		}
		lines = append(lines, line)
	}
	return lines
}

// renderResults shows the race's approved result in the Referee Approval
// grid - the same view Awards' View Results shows. A result that is no longer
// approved (or a race that left the schedule) holds the last approved version.
func (r *Regatta) renderResults(w *onAirWindow) {
	race, ok := r.raceByNumber(w.race)
	res := r.primaryResult(w.race)
	if !ok || !store.HasOfficialResult(res) {
		w.held = true
		return
	}
	w.held = false
	rows, _ := json.Marshal(res.Rows)
	print := race.RaceTitle() + "\n" + strings.Join(laneLines(race), "\n") + "\n" + string(rows)
	if print == w.print {
		return
	}
	w.print = print

	w.slot.RemoveAll()
	w.slot.Add(clock.ApprovalWindowContent(race.RaceTitle(), clock.ApprovalGrid(race, res.Rows), nil))
	w.slot.Refresh()
}

// refreshStreamerRow sets a row's three on-air buttons: "Clear ..." on the
// race its window shows, otherwise "Run/Show ...", enabled when the race has
// what that window needs. Clear is always enabled, so the STM can take a held
// window off air.
func (r *Regatta) refreshStreamerRow(row *raceRow) {
	if row.clockBtn == nil {
		return
	}
	n := row.raceNumber
	shown := func(kind onAirKind) bool { return r.onAir != nil && r.onAir.windows[kind].race == n }

	setOnAirButton(row.clockBtn, shown(onAirClock), common.ClearClockButtonText, common.RunClockButtonText,
		store.CanTrackWallClock(r.primaryStart(n)))
	race, _ := r.raceByNumber(n)
	setOnAirButton(row.lanesBtn, shown(onAirLanes), common.ClearLanesButtonText, common.ShowLanesButtonText,
		race.HasBoats())
	setOnAirButton(row.onAirResultsBtn, shown(onAirResults), common.ClearResultsButtonText, common.ShowResultsButtonText,
		store.HasOfficialResult(r.primaryResult(n)))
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
		case onAirClock:
			msgs = append(msgs, fmt.Sprintf(common.OnAirClockHeldFormat, w.race))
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

// primaryStart / primaryResult - race n in the primary team's mirrored logs.
func (r *Regatta) primaryStart(n int) store.StartRecord {
	if tt := r.teamLogs[persona.TeamPrimary]; tt != nil && tt.start != nil {
		return tt.start.Races[n]
	}
	return store.StartRecord{}
}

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
