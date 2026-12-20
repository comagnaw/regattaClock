package regatta

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// The Streamer's Results Slideshow is a fourth on-air window for a lunch or
// weather break: it cycles through every race with an approved result, in
// schedule order, each slide laid out exactly like the Results window, with
// a short blank between slides. It is started and stopped from the race
// tree's header and is separate from the Results window, so OBS can give it a
// break scene of its own.
//
// Cost: it builds one results grid when the session starts and only changes
// that grid's text and visibility from then on - two repaints per slide, no
// new canvas objects, so nothing accumulates in Fyne's texture cache however
// long the break. Its goroutine lives only while the slideshow runs.

const (
	// slideDwell - how long each race's result stays up.
	slideDwell = 8 * time.Second
	// slideBlank - the blank between one slide and the next.
	slideBlank = 500 * time.Millisecond
)

// onAirSlideshow is the slideshow window's kind. It is not one of the
// race-tree windows (windows[]), so the race buttons, refreshOnAir and the
// held banner never touch it; it takes the Results window's stacking spot,
// since the two are used at different times.
const onAirSlideshow = onAirCount

// slideshow is the slideshow window and its run state; all of it is touched
// only on the UI goroutine.
type slideshow struct {
	win  *onAirWindow
	grid *resultsGrid
	on   bool
	race int // the race on the current slide; 0 while there is none
	gen  int // bumped on every start and stop, so a step from a stopped run is dropped

	stop chan struct{}
	done chan struct{}
	once *sync.Once
}

// newSlideshow creates the slideshow window, blank and hidden, with a grid
// tall enough for the schedule's largest race. Its close button stops it.
func (r *Regatta) newSlideshow() *slideshow {
	rows := onAirLaneRows
	if r.schedule != nil {
		for _, sr := range r.schedule.Races {
			rows = max(rows, len(sr.Lanes))
		}
	}
	ss := &slideshow{
		win:  r.newOnAirWindow(onAirSlideshow, common.OnAirSlideshowTitle, r.resultsWindowSize()),
		grid: newResultsGrid(rows),
	}
	ss.grid.root.Hide()
	ss.win.slot.Add(ss.grid.root)
	ss.win.win.SetCloseIntercept(r.stopSlideshow)
	return ss
}

// slideshowBar is the Streamer's header row with the Start / Stop Slideshow
// button, right-aligned like Publish Schedule.
func (r *Regatta) slideshowBar() fyne.CanvasObject {
	r.slideshowBtn = widget.NewButton(common.StartSlideshowButtonText, r.toggleSlideshow)
	r.refreshSlideshowButton()
	return container.New(
		layout.NewCustomPaddedLayout(viewMargin/2, 0, viewMargin, viewMargin),
		container.NewHBox(layout.NewSpacer(), r.slideshowBtn),
	)
}

// refreshSlideshowButton shows Stop (highlighted) while the slideshow runs;
// otherwise Start, enabled once any race has an approved result.
func (r *Regatta) refreshSlideshowButton() {
	b := r.slideshowBtn
	if b == nil || r.onAir == nil {
		return
	}
	if r.onAir.slides.on {
		b.SetText(common.StopSlideshowButtonText)
		b.Importance = widget.HighImportance
		b.Enable()
		b.Refresh()
		return
	}
	b.SetText(common.StartSlideshowButtonText)
	b.Importance = widget.MediumImportance
	setEnabled(b, r.nextSlideRace(0) != 0)
	b.Refresh()
}

func (r *Regatta) toggleSlideshow() {
	if r.onAir == nil {
		return
	}
	if r.onAir.slides.on {
		r.stopSlideshow()
		return
	}
	r.startSlideshow()
}

// startSlideshow opens the slideshow window on the first approved race and
// starts the cycle.
func (r *Regatta) startSlideshow() {
	ss := r.onAir.slides
	if ss.on {
		return
	}
	ss.on = true
	ss.gen++
	ss.race = 0
	r.advanceSlide()
	r.showOnAirWindow(ss.win)
	ss.stop, ss.done, ss.once = make(chan struct{}), make(chan struct{}), &sync.Once{}
	go r.runSlideshow(ss.gen, ss.stop, ss.done)
	r.refreshSlideshowButton()
	applog.Info("slideshow started", "component", "streamer")
}

// stopSlideshow stops the cycle and hides the window: the Stop button and
// the window's own close button.
func (r *Regatta) stopSlideshow() {
	if r.onAir == nil || !r.onAir.slides.on {
		return
	}
	ss := r.onAir.slides
	ss.on = false
	ss.gen++
	ss.haltRunner()
	r.hideOnAirWindow(ss.win)
	r.refreshSlideshowButton()
	applog.Info("slideshow stopped", "component", "streamer")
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

// blankSlide clears the window between slides.
func (r *Regatta) blankSlide() {
	r.onAir.slides.grid.root.Hide()
}

// advanceSlide puts the next approved race after the current one up, from
// the results as they are now: a race approved during the break joins, an
// un-approved one drops out, a revised one shows its new version. With none
// approved the window stays blank and the cycle keeps looking.
func (r *Regatta) advanceSlide() {
	ss := r.onAir.slides
	ss.race = r.nextSlideRace(ss.race)
	pr, ok := r.primaryPublishable(ss.race)
	if !ok {
		ss.race = 0
		ss.grid.root.Hide()
		return
	}
	ss.grid.set(onAirResultsTitle(pr), onAirResultRows(pr))
	ss.grid.root.Show()
	growOnAirWindow(ss.win, ss.grid.root)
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
