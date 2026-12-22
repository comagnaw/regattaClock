package regatta

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The Streamer's Intermission Overlay is the break scenes' layout: the
// results slideshow, the break message (streamer_broadcast.go), the time of
// day and the title bar. The slideshow cycles
// through every race with an approved result, in schedule order, each slide
// laid out exactly like the Results Overlay, with a short blank between
// slides. It runs for the whole session, so the overlay is always ready for
// a break scene; with no approved result yet it shows no slide.
//
// Cost: it builds one results grid when the session starts and only changes
// that grid's text and visibility from then on - two repaints per slide, no
// new canvas objects, so nothing accumulates in Fyne's texture cache however
// long the session.

const (
	// slideDwell - how long each race's result stays up.
	slideDwell = 8 * time.Second
	// slideBlank - the blank between one slide and the next.
	slideBlank = 500 * time.Millisecond
)

// Intermission Overlay spots and sizes, in canvas pixels: the slides where
// OBS placed the Results Slideshow window, the time of day below the break
// message's band.
const (
	slideshowTop  = float32(203)
	timeOfDaySize = float32(60)
	timeOfDayTop  = float32(850)
)

// onAirIntermission is the Intermission Overlay's kind. It is not one of the
// race-tree windows (windows[]), so the race buttons, refreshOnAir's race
// redraws and the held banner never touch it.
const onAirIntermission = onAirCount

// intermissionOverlay is the Intermission Overlay's parts.
type intermissionOverlay struct {
	*overlayStage
	grid      *resultsGrid
	slide     *overlayPart
	message   *canvas.Text // the break message; empty with no reason
	msgPart   *overlayPart
	timeOfDay *overlayPart
}

// newIntermissionOverlay builds the Intermission Overlay at scale k: no
// slide, the time of day in s.timeOfDay.
func (r *Regatta) newIntermissionOverlay(s *streamer, k float32) *intermissionOverlay {
	o := &intermissionOverlay{
		overlayStage: newOverlayStage(k, true),
		grid:         newResultsGrid(r.resultsGridRows(), r.resultsGridScale(k)),
	}
	o.grid.root.Hide()
	o.slide = o.add(&overlayPart{obj: o.grid.root, anchor: anchorTopCentre, x: canvasWidth / 2, y: slideshowTop})
	o.message = text.OverlayLineCenter(common.EmptyString, breakMessageSize*k)
	o.message.Color = uitheme.White
	o.msgPart = o.add(&overlayPart{obj: o.message, anchor: anchorTopCentre, x: canvasWidth / 2, y: breakMessageTop})
	s.timeOfDay = text.OverlayLineCenter(timeOfDayNow(), timeOfDaySize*k)
	s.timeOfDay.Color = uitheme.White
	o.timeOfDay = o.add(&overlayPart{obj: s.timeOfDay, anchor: anchorTopCentre, x: canvasWidth / 2, y: timeOfDayTop})
	return o
}

// timeOfDayNow is the time of day the Intermission Overlay shows: this
// machine's NTP-corrected local time, 24-hour.
func timeOfDayNow() string { return trueNow().Format(common.OverlayTimeOfDayLayout) }

// slideshow is the Intermission Overlay and the slideshow's run state; all
// of it is touched only on the UI goroutine.
type slideshow struct {
	win     *onAirWindow
	overlay *intermissionOverlay
	grid    *resultsGrid
	race    int // the race on the current slide; 0 while there is none
	gen     int // bumped on every start and on close, so a step from a stopped run is dropped

	stop chan struct{}
	done chan struct{}
	once *sync.Once
}

// newSlideshow opens the Intermission Overlay at scale k, with no slide
// yet.
func (r *Regatta) newSlideshow(s *streamer, k float32) *slideshow {
	o := r.newIntermissionOverlay(s, k)
	return &slideshow{
		win:     r.openOverlay(onAirIntermission, common.OnAirIntermissionOverlayTitle, o.overlayStage),
		overlay: o,
		grid:    o.grid,
	}
}

// startSlideshow puts the first approved race up, if there is one, and
// starts the cycle, which runs for the whole session.
func (r *Regatta) startSlideshow() {
	r.advanceSlide()
	if onAirBackgroundOn {
		r.startSlideshowRunner()
	}
	applog.Info("slideshow started", "component", "streamer")
}

// startSlideshowRunner starts the cycle's goroutine.
func (r *Regatta) startSlideshowRunner() {
	ss := r.onAir.slides
	ss.gen++
	ss.stop, ss.done, ss.once = make(chan struct{}), make(chan struct{}), &sync.Once{}
	go r.runSlideshow(ss.gen, ss.stop, ss.done)
}

// haltRunner stops the cycle's goroutine and waits for it. Safe to call when
// none is running, and more than once.
func (ss *slideshow) haltRunner() {
	if ss.stop == nil {
		return
	}
	ss.once.Do(func() { close(ss.stop) })
	<-ss.done
	ss.stop = nil
}

// runSlideshow is the cycle: each slide stays up slideDwell, then the window
// blanks for slideBlank and the next race goes up. Each step runs on the UI
// goroutine and is dropped if this run (gen) has since been stopped.
func (r *Regatta) runSlideshow(gen int, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	wait := func(d time.Duration) bool {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-stop:
			return false
		case <-t.C:
			return true
		}
	}
	step := func(fn func()) {
		fyne.Do(func() {
			if r.onAir != nil && r.onAir.slides.gen == gen {
				fn()
			}
		})
	}
	for {
		if !wait(slideDwell) {
			return
		}
		step(r.blankSlide)
		if !wait(slideBlank) {
			return
		}
		step(r.advanceSlide)
	}
}

// blankSlide takes the slide down between slides.
func (r *Regatta) blankSlide() {
	r.onAir.slides.grid.root.Hide()
	r.onAir.slides.overlay.stage.Refresh()
}

// advanceSlide puts the next approved race after the current one up, from
// the results as they are now: a race approved during the break joins, an
// un-approved one drops out, a revised one shows its new version. With none
// approved there is no slide and the cycle keeps looking.
func (r *Regatta) advanceSlide() {
	ss := r.onAir.slides
	ss.race = r.nextSlideRace(ss.race)
	pr, ok := r.primaryPublishable(ss.race)
	if !ok {
		ss.race = 0
		r.blankSlide()
		return
	}
	ss.grid.set(onAirResultsTitle(pr), onAirResultRows(pr))
	ss.grid.root.Show()
	ss.overlay.stage.Refresh() // re-centre: the table's width follows the race
}

// nextSlideRace is the first race after race after (0: from the start) in
// schedule order with an approved primary-team result, wrapping round to the
// first; 0 when there is none. A race no longer on the schedule restarts
// from the first.
func (r *Regatta) nextSlideRace(after int) int {
	if r.schedule == nil {
		return 0
	}
	first, passed := 0, after == 0
	for _, sr := range r.schedule.Races {
		n := sr.RaceNumber
		if r.hasApprovedPrimary(n) {
			if first == 0 {
				first = n
			}
			if passed && n != after {
				return n
			}
		}
		if n == after {
			passed = true
		}
	}
	return first
}

// hasApprovedPrimary reports whether race n has an approved, not cancelled,
// primary-team result - the Show Results gate, without building the view.
func (r *Regatta) hasApprovedPrimary(n int) bool {
	tt := r.teamLogs[persona.TeamPrimary]
	if tt == nil || tt.finish == nil {
		return false
	}
	res, ok := tt.finish.Races[n]
	return ok && store.HasOfficialResult(res)
}
