package regatta

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"

	"github.com/comagnaw/regattaClock/internal/common"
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

	// A race drag (race set): the race picked up, its round's group, the
	// races moving (the group with Shift held), and the race number they
	// would go before - 0 for no move. gap marks that place; warn says
	// when it would put a round before the one feeding it.
	race    bool
	moving  []int
	group   []int
	raceNum int
	before  int
	gap     *canvas.Rectangle
	warn    *canvas.Text
}

// dragModifiers are the keys held down during a drag. Tests replace it:
// the test driver can't report them.
var dragModifiers = func() fyne.KeyModifier {
	if d, ok := fyne.CurrentApp().Driver().(desktop.Driver); ok {
		return d.CurrentKeyModifiers()
	}
	return 0
}

// Auto-scroll: within dragEdge of the list's top or bottom the list scrolls
// every dragTick, faster the nearer the edge, up to dragMaxStep.
const (
	dragEdge    = float32(48)
	dragMaxStep = float32(28)
	dragTick    = 30 * time.Millisecond
)

func newCrewDrag() *crewDrag {
	d := &crewDrag{label: text.Bold(""), warn: text.Bold("")}
	bg := canvas.NewRectangle(uitheme.Color(theme.ColorNameButton))
	bg.StrokeWidth = 2
	bg.CornerRadius = 4
	d.ghost = container.NewStack(bg, container.NewPadded(container.NewVBox(d.label, d.warn)))
	d.ghost.Hide()
	d.gap = canvas.NewRectangle(uitheme.ChosenOutline())
	d.gap.Hide()
	d.layer = container.NewWithoutLayout(d.gap, d.ghost)
	return d
}

// ghostOffset puts the ghost below and right of the pointer.
const ghostOffset = float32(14)

// gapHeight is the bar marking where a dragged race would go.
const gapHeight = float32(4)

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
		d.active, d.race, d.from, d.target = true, false, hsc.Spot{Race: race, Lane: lane}, hsc.Spot{}
		v.startDrag(l.School)
		v.selectLane(race, lane)
	}
	v.follow(pos)
}

// startDrag shows the ghost with title, starts auto-scroll, and takes Esc
// to cancel.
func (v *hscView) startDrag(title string) {
	d := v.drag
	d.setGhost(title, "")
	bg := d.ghost.Objects[0].(*canvas.Rectangle)
	bg.FillColor, bg.StrokeColor = uitheme.Color(theme.ColorNameButton), uitheme.ChosenOutline()
	d.gap.FillColor = uitheme.ChosenOutline()
	d.ghost.Show()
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

// setGhost sets the ghost's title and warning line, sized to fit.
func (d *crewDrag) setGhost(title, warn string) {
	d.label.Text, d.label.Color = title, uitheme.Color(theme.ColorNameForeground)
	d.warn.Text, d.warn.Color = warn, uitheme.Color(theme.ColorNameWarning)
	if warn == "" {
		d.warn.Hide()
	} else {
		d.warn.Show()
	}
	d.label.Refresh()
	d.warn.Refresh()
	d.ghost.Resize(d.ghost.MinSize())
}

// follow moves the ghost to the pointer at pos and finds the target under it.
func (v *hscView) follow(pos fyne.Position) {
	d := v.drag
	d.pointer = pos
	layerAt := fyne.CurrentApp().Driver().AbsolutePositionForObject(d.layer)
	v.retarget() // sizes the ghost for what it now says
	// Below and right of the pointer, so the lane or gap it points at stays
	// in sight; left of it where the right edge would cut it off.
	x := pos.X - layerAt.X + ghostOffset
	if w := d.ghost.Size().Width; x+w > d.layer.Size().Width {
		x = pos.X - layerAt.X - ghostOffset - w
	}
	d.ghost.Move(fyne.NewPos(max(0, x), pos.Y-layerAt.Y+ghostOffset))
}

// dragRace follows a drag on a race card's heading: the race moves, or
// with Shift held its event's whole round, into the gap between two cards.
func (v *hscView) dragRace(race int, pos fyne.Position) {
	d := v.drag
	if !d.active {
		if v.draft == nil || race < 1 || race > len(v.draft.Races) {
			return
		}
		d.active, d.race, d.raceNum, d.before = true, true, race, 0
		d.group = hsc.RoundGroup(v.draft.Races, race)
		v.startDrag("")
		v.selectLane(race, 0)
	}
	d.moving = []int{d.raceNum}
	if dragModifiers()&fyne.KeyModifierShift != 0 && len(d.group) > 1 {
		d.moving = d.group
	}
	v.follow(pos)
}

// retarget finds what the pointer is over: for a crew the lane, outlined;
// for a race the gap between cards, marked.
func (v *hscView) retarget() {
	if v.drag.race {
		v.retargetRace()
		return
	}
	t := v.laneAt(v.drag.pointer)
	if t == v.drag.from {
		t = hsc.Spot{} // its own lane is no move
	}
	if t != v.drag.target {
		v.drag.target = t
		v.draftRunning.Refresh()
	}
}

// retargetRace marks the gap under the pointer, if moving the races there
// changes the day, and says in the ghost what moves and any round it would
// put out of order.
func (v *hscView) retargetRace() {
	d := v.drag
	races := v.draft.Races
	r := races[d.raceNum-1]
	title := raceTitle(r)
	if len(d.moving) > 1 {
		title = fmt.Sprintf(common.HSCDragRoundFormat, r.Class, plural(hsc.RoundBase(r.Flight)), len(d.moving))
	}
	before, y := v.gapAt(d.pointer)
	warn := ""
	if before != 0 && noMove(d.moving, before) {
		before = 0
	}
	if before != 0 {
		out, _, err := hsc.MovedRaces(races, d.moving, before)
		if err != nil {
			before = 0
		} else if later, earlier := hsc.OutOfOrder(out, r.Class); later != "" {
			warn = fmt.Sprintf(common.HSCMoveOrderWarning, r.Class, later, r.Class, earlier)
		}
	}
	d.before = before
	d.setGhost(title, warn)
	if before == 0 {
		d.gap.Hide()
		return
	}
	dr := fyne.CurrentApp().Driver()
	layerAt, listAt := dr.AbsolutePositionForObject(d.layer), dr.AbsolutePositionForObject(v.draftRunning)
	d.gap.Resize(fyne.NewSize(v.draftRunning.Size().Width, gapHeight))
	d.gap.Move(fyne.NewPos(listAt.X-layerAt.X, y-layerAt.Y-gapHeight/2))
	d.gap.Show()
}

// noMove reports whether putting moving before race before leaves the day
// as it is: moving already runs together, just there.
func noMove(moving []int, before int) bool {
	for i := 1; i < len(moving); i++ {
		if moving[i] != moving[i-1]+1 {
			return false // spread out: gathering them is a move
		}
	}
	return before == moving[0] || before == moving[len(moving)-1]+1
}

// gapAt is the place between cards at pos in the window: the race number a
// race dropped there goes before, and the gap's height in the window. Over
// a race card's top half that is the race; its bottom half, the race after;
// a break strip, the race after the break. 0 off the list.
func (v *hscView) gapAt(pos fyne.Position) (before int, y float32) {
	dr := fyne.CurrentApp().Driver()
	listAt, listSize := dr.AbsolutePositionForObject(v.draftRunning), v.draftRunning.Size()
	if !inside(pos, listAt, listSize) {
		return 0, 0
	}
	for _, c := range v.draftCards {
		at := dr.AbsolutePositionForObject(c.root)
		h := c.root.Size().Height
		if at.IsZero() || pos.Y < at.Y || pos.Y >= at.Y+h {
			continue
		}
		switch {
		case c.raceNum != 0 && pos.Y < at.Y+h/2:
			return c.raceNum, at.Y
		case c.raceNum != 0:
			return c.raceNum + 1, at.Y + h
		case c.barAfter != 0:
			return c.barAfter + 1, at.Y + h/2
		}
	}
	return 0, 0
}

// raceTitle is a race as the ghost names it: "#14 W-2x Heat 2".
func raceTitle(r hsc.Race) string {
	return strings.TrimSpace(fmt.Sprintf(common.HSCDragRaceFormat, r.Number, r.Class, r.Flight))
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
	if d.race {
		moving, before := d.moving, d.before
		v.endDrag()
		if before == 0 {
			v.draftRunning.Refresh()
			return
		}
		v.doMoveTo(moving, before)
		return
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
	d.active, d.target, d.race, d.before = false, hsc.Spot{}, false, 0
	d.gap.Hide()
	if d.done != nil {
		d.ticker.Stop()
		close(d.done)
		d.done = nil
	}
	d.ghost.Hide()
	v.r.window.Canvas().SetOnTypedKey(d.keys)
	d.keys = nil
}
