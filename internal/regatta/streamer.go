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
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/clock"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/nativewin"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/timesync"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Streamer (STM) persona's on-air windows, which OBS captures as Window
// Capture sources: the Race Overlay (streamer_race.go), the race scenes'
// whole layout on one window (docs/features/personas/streamer-overlays.md),
// and the Results window. Each shows either nothing or the race the STM
// picked from the race tree; only an STM action changes which. The picked
// race's data stays live.

// onAirKind names one of the on-air windows.
type onAirKind int

const (
	onAirRace onAirKind = iota
	onAirResults
	onAirCount
)

// onAirTick - how often the overlay clock repaints, as the race clock does.
const onAirTick = 100 * time.Millisecond

// onAirWindow is one on-air window and what it is showing.
type onAirWindow struct {
	kind    onAirKind
	name    string // "Race Overlay", "Results" - the title suffix and the switch-dialog name
	win     fyne.Window
	slot    *fyne.Container // the content: empty when blank
	race    int             // 0 when blank
	print   string          // fingerprint of what is drawn, so an unchanged reload is not redrawn
	held    bool            // the race's data went away; the window holds its last content
	visible bool            // on screen: the Race Overlay always; Results once a race-tree button opens it, until its close button
	placed  bool            // moved to its spot; after that it stays wherever the STM puts it
}

// streamer is the STM session's on-air state. Everything but the clock fields
// guarded by mu is touched only on the UI goroutine.
type streamer struct {
	windows [onAirCount]*onAirWindow

	race         *raceOverlay
	clockTime    *canvas.Text // the Race Overlay's running clock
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

// openOnAirWindows creates the on-air windows and starts the clock's ticker.
// Called once per Streamer session, before the race tree. The Race Overlay
// opens blank, behind the race tree, and stays open for the session; the
// Results window opens hidden, until the STM puts a result on air.
func (r *Regatta) openOnAirWindows() {
	if r.onAir != nil {
		return
	}
	s := &streamer{
		stopTicker: make(chan struct{}),
		tickerDone: make(chan struct{}),
	}
	s.windows[onAirRace] = r.openRaceOverlay(s)
	// The Results window's size is fixed, so an OBS crop and scale stay
	// valid, and measured from the schedule.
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
// working. The first time, it goes to its spot (placeOnAirWindow);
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

// placeOnAirWindow moves the Results window (or the Results Slideshow, used
// at another time) to the top left of the race tree's monitor's work area,
// in front of the Race Overlay there.
func (r *Regatta) placeOnAirWindow(w *onAirWindow) {
	nativewin.Stack(nativeHandle(r.window), nativeHandle(w.win), 0, w.win.Canvas().Size().Height, 0)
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

// hideOnAirWindow is the Results window's own close button: it hides the
// window, keeping it and the race it shows. The next race-tree button for
// that window brings it back. (The Race Overlay's close button does
// nothing.)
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

// toggleOnAir is a race-tree on-air button: Show / Clear Race for the Race
// Overlay's clock and lanes, Show / Clear Results for the Results window.
// Pressed on the race it is showing, it blanks it. Pressed on another race
// while it shows one, it asks first (parented to the race tree, never to an
// on-air window); Cancel leaves it as it was.
func (r *Regatta) toggleOnAir(n int, kind onAirKind) {
	if r.onAir == nil {
		return
	}
	w := r.onAir.windows[kind]
	switch {
	case w.race == n:
		r.setOnAir(0, kind)
	case w.race != 0:
		msg := fmt.Sprintf(common.OnAirSwitchFormat, w.name, w.race, n)
		if kind == onAirRace {
			msg = fmt.Sprintf(common.OnAirRaceSwitchFormat, w.race, n)
		}
		d := dialog.NewConfirm(common.OnAirSwitchTitle, msg, func(yes bool) {
			if yes {
				r.setOnAir(n, kind)
			}
		}, r.window)
		d.SetConfirmText(common.OnAirSwitchConfirmText)
		d.SetDismissText(common.CancelButtonText)
		d.Show()
	default:
		r.setOnAir(n, kind)
	}
}

// setOnAir points the window kind at race n and draws it, opening the
// Results window if it is not on screen; n of 0 blanks it and leaves it open.
func (r *Regatta) setOnAir(n int, kind onAirKind) {
	w := r.onAir.windows[kind]
	applog.Info("on-air window changed", "component", "streamer", "window", w.name, "from", w.race, "to", n)
	w.race = n
	w.print = common.EmptyString
	w.held = false
	switch {
	case n == 0 && kind == onAirRace:
		r.clearRace()
	case n == 0:
		w.slot.RemoveAll()
		w.slot.Refresh()
	default:
		r.renderOnAir(w)
		r.showOnAirWindow(w)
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
	r.renderTitleBar(r.onAir.race)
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
	case onAirRace:
		r.renderRace(w)
	case onAirResults:
		r.renderResults(w)
	}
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

// growOnAirWindow widens or heightens the Results window whose new content no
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
// race its window shows, otherwise "Show ...", enabled when the race has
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
	setOnAirButton(row.raceBtn, shown(onAirRace), common.ClearRaceButtonText, common.ShowRaceButtonText,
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
		case onAirRace:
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

// runTicker repaints the overlay clock every onAirTick while it runs. It lives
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
