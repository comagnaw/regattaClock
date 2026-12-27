package regatta

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// The box around the chosen event's races in the running list. An event's
// races are seldom all together - its heats may be, its Final is later -
// so each run of adjacent races (and the break strips inside it) shares one
// box: its top edge on the run's first card, its bottom edge on the last,
// its sides on every card. The list leaves a gap between rows, so the sides
// reach half of it above and below and meet their neighbours'.

// eventRun says how a row sits in a run of the chosen event's races.
type eventRun struct {
	on, first, last bool
}

// frameWidth is the box's line width.
const frameWidth = float32(2)

// eventFrame is a card's part of the box.
type eventFrame struct {
	root               *fyne.Container
	top, bottom        *canvas.Rectangle
	left, right        *canvas.Rectangle
	first, last, shown bool
}

func newEventFrame() *eventFrame {
	f := &eventFrame{}
	edge := func() *canvas.Rectangle { return canvas.NewRectangle(color.Transparent) }
	f.top, f.bottom, f.left, f.right = edge(), edge(), edge(), edge()
	f.root = container.New(f, f.left, f.right, f.top, f.bottom)
	f.root.Hide()
	return f
}

// set shows the card's part of the box for run, in the theme's colour.
func (f *eventFrame) set(run eventRun) {
	if !run.on {
		f.root.Hide()
		return
	}
	f.first, f.last = run.first, run.last
	c := uitheme.EventOutline()
	for _, e := range []*canvas.Rectangle{f.top, f.bottom, f.left, f.right} {
		e.FillColor = c
	}
	f.root.Show()
	f.root.Refresh()
}

// Layout places the edges: the sides full height, reaching into the gaps
// shared with the run's other cards; top and bottom only at the run's ends.
func (f *eventFrame) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	reach := theme.Padding() / 2
	up, down := reach, reach
	if f.first {
		up = 0
	}
	if f.last {
		down = 0
	}
	side := fyne.NewSize(frameWidth, size.Height+up+down)
	f.left.Resize(side)
	f.left.Move(fyne.NewPos(0, -up))
	f.right.Resize(side)
	f.right.Move(fyne.NewPos(size.Width-frameWidth, -up))
	f.top.Resize(fyne.NewSize(size.Width, frameWidth))
	f.top.Move(fyne.NewPos(0, 0))
	f.bottom.Resize(fyne.NewSize(size.Width, frameWidth))
	f.bottom.Move(fyne.NewPos(0, size.Height-frameWidth))
	if f.first {
		f.top.Show()
	} else {
		f.top.Hide()
	}
	if f.last {
		f.bottom.Show()
	} else {
		f.bottom.Hide()
	}
}

// MinSize is nothing: the box takes the card's size.
func (f *eventFrame) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

// eventRunAt is how running-list row i sits in a run of event's races: a
// race of the event, or a break strip between two of them, is on; first
// and last when the row before or after isn't.
func eventRunAt(rows []draftRow, i int, event string) eventRun {
	in := func(j int) bool {
		if j < 0 || j >= len(rows) || event == "" {
			return false
		}
		if r := rows[j].race; r != nil {
			return r.Class == event
		}
		// A break strip belongs to a run when the races either side do.
		return j > 0 && j+1 < len(rows) && rows[j-1].race != nil && rows[j+1].race != nil &&
			rows[j-1].race.Class == event && rows[j+1].race.Class == event
	}
	if !in(i) {
		return eventRun{}
	}
	return eventRun{on: true, first: !in(i - 1), last: !in(i + 1)}
}
