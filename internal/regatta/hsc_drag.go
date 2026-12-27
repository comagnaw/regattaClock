package regatta

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// Dragging a crew in the Draft tab's By race list (spike, step 3): press on
// a crew's cell and move, and a ghost with the school follows the pointer;
// the lane under it is outlined; let go there and the crew moves (or swaps
// with the crew in it) through the same MoveBoat a Move / Swap does. Near the
// list's top or bottom edge the list scrolls, so a crew can go to any race.
// A click still chooses the crew - only a press that moves is a drag.

// crewDrag is the drag in progress, if any.
type crewDrag struct {
	active  bool
	from    hsc.Spot
	target  hsc.Spot      // the lane under the pointer; zero for none
	pointer fyne.Position // in the window
	layer   *fyne.Container
	ghost   *fyne.Container
	label   *canvas.Text
	ticker  *time.Ticker
	done    chan struct{}
	// keys is the window's key handler before the drag, put back after it:
	// while dragging, Esc cancels.
	keys func(*fyne.KeyEvent)
}

// Auto-scroll: within dragEdge of the list's top or bottom the list scrolls
// every dragTick, faster the nearer the edge, up to dragMaxStep.
const (
	dragEdge    = float32(48)
	dragMaxStep = float32(28)
	dragTick    = 30 * time.Millisecond
)

func newCrewDrag() *crewDrag {
	d := &crewDrag{label: text.Bold("")}
	bg := canvas.NewRectangle(uitheme.Color(theme.ColorNameButton))
	bg.StrokeWidth = 2
	bg.CornerRadius = 4
	d.ghost = container.NewStack(bg, container.NewPadded(d.label))
	d.ghost.Hide()
	d.layer = container.NewWithoutLayout(d.ghost)
	return d
}

// dragCrew follows a drag that started on race's lane: the first call starts
// it - for a lane with a crew or a placeholder - and every call moves the
// ghost and finds the lane under the pointer.
func (v *hscView) dragCrew(race, lane int, pos fyne.Position) {
	d := v.drag
	if !d.active {
		if v.draft == nil || race < 1 || race > len(v.draft.Races) {
			return
		}
		l := v.draft.Races[race-1].Lanes[lane]
		if l.School == "" {
			return // an empty lane has nothing to drag
		}
		d.active, d.from, d.target = true, hsc.Spot{Race: race, Lane: lane}, hsc.Spot{}
		d.label.Text = l.School
		d.label.Color = uitheme.Color(theme.ColorNameForeground)
		d.label.Refresh()
		bg := d.ghost.Objects[0].(*canvas.Rectangle)
		bg.FillColor, bg.StrokeColor = uitheme.Color(theme.ColorNameButton), uitheme.ChosenOutline()
		d.ghost.Resize(d.ghost.MinSize())
		d.ghost.Show()
		v.selectLane(race, lane)
		v.startAutoScroll()
		c := v.r.window.Canvas()
		d.keys = c.OnTypedKey()
		c.SetOnTypedKey(func(k *fyne.KeyEvent) {
			if k.Name == fyne.KeyEscape {
				v.cancelDrag()
				return
			}
			if d.keys != nil {
				d.keys(k)
			}
		})
	}
	d.pointer = pos
	layerAt := fyne.CurrentApp().Driver().AbsolutePositionForObject(d.layer)
	size := d.ghost.Size()
	d.ghost.Move(fyne.NewPos(pos.X-layerAt.X-size.Width/2, pos.Y-layerAt.Y-size.Height/2))
	v.retarget()
}

// retarget outlines the lane under the pointer, redrawing the list only
// when that lane changes.
func (v *hscView) retarget() {
	t := v.laneAt(v.drag.pointer)
	if t == v.drag.from {
		t = hsc.Spot{} // its own lane is no move
	}
	if t != v.drag.target {
		v.drag.target = t
		v.draftRunning.Refresh()
	}
}

// laneAt is the race and lane of the crew cell at pos in the window, among
// the cards on show in the running list; zero when there is none.
func (v *hscView) laneAt(pos fyne.Position) hsc.Spot {
	dr := fyne.CurrentApp().Driver()
	listAt, listSize := dr.AbsolutePositionForObject(v.draftRunning), v.draftRunning.Size()
	if !inside(pos, listAt, listSize) {
		return hsc.Spot{}
	}
	for _, c := range v.draftCards {
		if c.raceNum == 0 || !c.race.Visible() {
			continue
		}
		for row := range c.taps {
			for lane, tc := range c.taps[row] {
				at := dr.AbsolutePositionForObject(tc)
				if at.IsZero() { // a card the list isn't showing now
					continue
				}
				if inside(pos, at, tc.Size()) {
					return hsc.Spot{Race: c.raceNum, Lane: lane + 1}
				}
			}
		}
	}
	return hsc.Spot{}
}

func inside(p, at fyne.Position, size fyne.Size) bool {
	return p.X >= at.X && p.X < at.X+size.Width && p.Y >= at.Y && p.Y < at.Y+size.Height
}

// dragTicker runs auto-scroll on a timer. Tests turn it off and step it
// themselves: the test driver runs fyne.Do on the timer's goroutine, where
// the app's driver queues it on the UI thread.
var dragTicker = true

// startAutoScroll scrolls the list while the pointer is near its top or
// bottom edge, for as long as the drag lasts.
func (v *hscView) startAutoScroll() {
	d := v.drag
	if !dragTicker {
		return
	}
	d.ticker, d.done = time.NewTicker(dragTick), make(chan struct{})
	ticker, done := d.ticker, d.done
	go func() {
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				fyne.Do(v.autoScrollStep)
			}
		}
	}()
}

// autoScrollStep scrolls the list one step when the pointer is near an
// edge, then finds the lane under the pointer again.
func (v *hscView) autoScrollStep() {
	d := v.drag
	if !d.active {
		return
	}
	if step := scrollStep(d.pointer.Y, fyne.CurrentApp().Driver().AbsolutePositionForObject(v.draftRunning).Y, v.draftRunning.Size().Height); step != 0 {
		v.draftRunning.ScrollToOffset(max(0, v.draftRunning.GetScrollOffset()+step))
		v.retarget()
	}
}

// scrollStep is how far to scroll for a pointer at y over a list from top
// to top+height: up (negative) near the top, down near the bottom, faster
// nearer the edge; 0 away from both.
func scrollStep(y, top, height float32) float32 {
	switch from := y - top; {
	case from < dragEdge:
		return -dragMaxStep * min(1, (dragEdge-from)/dragEdge)
	case from > height-dragEdge:
		return dragMaxStep * min(1, (from-(height-dragEdge))/dragEdge)
	}
	return 0
}

// dropCrew ends the drag: on a lane, the crew moves there (swapping with a
// crew in it); anywhere else, nothing changes.
func (v *hscView) dropCrew() {
	d := v.drag
	if !d.active {
		return // cancelled with Esc, or never started
	}
	from, to := d.from, d.target
	v.endDrag()
	if to.Race == 0 {
		v.draftRunning.Refresh()
		return
	}
	v.doMoveBoat(from, to)
}

// cancelDrag drops the drag without moving anything; letting go afterwards
// does nothing.
func (v *hscView) cancelDrag() {
	if !v.drag.active {
		return
	}
	v.endDrag()
	v.draftRunning.Refresh()
}

// endDrag stops scrolling, hides the ghost and gives the window its keys
// back.
func (v *hscView) endDrag() {
	d := v.drag
	d.active, d.target = false, hsc.Spot{}
	if d.done != nil {
		d.ticker.Stop()
		close(d.done)
		d.done = nil
	}
	d.ghost.Hide()
	v.r.window.Canvas().SetOnTypedKey(d.keys)
	d.keys = nil
}
