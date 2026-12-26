package regatta

import (
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/text"
)

// The Format & Times tab's event order: the order Build lays the events
// out in - first rounds, then semi-finals, then finals. It is a setting, so
// a rebuild keeps it, as it keeps the seeds.

// eventOrder is the event-order section.
type eventOrder struct {
	root    fyne.CanvasObject
	list    *widget.List
	events  []hsc.Event       // in the order on show
	rounds  map[string]string // class -> "4 Heats, Final", as built now
	sel     int               // the event chosen, or -1
	buttons []*widget.Button
	// built says a changed order waits for a rebuild; rebuild runs it.
	built   *widget.Label
	rebuild *widget.Button
	changed bool // the order changed since the draft was built
}

// eventOrderHeight shows about eight events before the list scrolls.
const eventOrderHeight = float32(300)

func (v *hscView) newEventOrder() *eventOrder {
	o := &eventOrder{sel: -1}
	o.list = widget.NewList(
		func() int { return len(o.events) },
		func() fyne.CanvasObject {
			return container.NewHBox(text.BoldLabel(""), text.Note(""))
		},
		func(i widget.ListItemID, c fyne.CanvasObject) {
			if i >= len(o.events) {
				return
			}
			row := c.(*fyne.Container)
			row.Objects[0].(*widget.Label).SetText(o.events[i].Class)
			row.Objects[1].(*widget.Label).SetText(o.rounds[o.events[i].Class])
		},
	)
	o.list.OnSelected = func(i widget.ListItemID) { o.sel = i; o.enable() }
	o.list.OnUnselected = func(widget.ListItemID) { o.sel = -1; o.enable() }
	strut := canvas.NewRectangle(color.Transparent)
	strut.SetMinSize(fyne.NewSize(0, eventOrderHeight))

	move := func(to func(i int) int) func() {
		return func() {
			if o.sel >= 0 {
				v.moveEvent(o.sel, to(o.sel))
			}
		}
	}
	o.buttons = []*widget.Button{
		widget.NewButton(common.HSCOrderUp, move(func(i int) int { return i - 1 })),
		widget.NewButton(common.HSCOrderDown, move(func(i int) int { return i + 1 })),
		widget.NewButton(common.HSCOrderTop, move(func(int) int { return 0 })),
		widget.NewButton(common.HSCOrderBottom, move(func(int) int { return len(o.events) - 1 })),
	}
	reset := widget.NewButton(common.HSCOrderReset, v.resetEventOrder)
	row := container.NewHBox()
	for _, b := range o.buttons {
		row.Add(b)
	}
	row.Add(reset)
	o.built = text.NoteWrapping(common.HSCOrderBuiltNote)
	o.built.Importance = widget.WarningImportance
	o.rebuild = widget.NewButton(common.HSCRebuildButton, v.confirmRebuild)
	o.root = container.NewVBox(
		text.BoldLabel(common.HSCOrderLabel),
		text.NoteWrapping(common.HSCOrderNote),
		container.NewStack(strut, o.list),
		row,
		container.NewBorder(nil, nil, nil, o.rebuild, o.built),
	)
	o.enable()
	return o
}

// enable turns the move buttons on for a chosen event, and shows the
// rebuild prompt while a changed order waits for one.
func (o *eventOrder) enable() {
	for i, b := range o.buttons {
		on := o.sel >= 0
		if i%2 == 0 { // up, to top
			on = on && o.sel > 0
		} else { // down, to bottom
			on = on && o.sel < len(o.events)-1
		}
		if on {
			b.Enable()
		} else {
			b.Disable()
		}
	}
	if o.changed {
		o.built.Show()
		o.rebuild.Show()
	} else {
		o.built.Hide()
		o.rebuild.Hide()
	}
}

// fillEventOrder lists the events in the current order, each with the
// races it gets as the settings stand.
func (v *hscView) fillEventOrder() {
	o := v.order
	if o == nil {
		return
	}
	o.events, o.rounds = nil, map[string]string{}
	if v.regatta != nil {
		o.events = hsc.OrderEvents(v.regatta.Events, v.settings.EventOrder)
		if opts, err := v.settings.Options(v.schoolList); err == nil {
			if d, err := hsc.Build(*v.regatta, opts); err == nil {
				o.rounds = eventRounds(d.Races)
			}
		}
	}
	if !v.placed() {
		o.changed = false
	}
	if o.sel >= len(o.events) {
		o.sel = -1
	}
	o.list.Refresh()
	o.enable()
}

// moveEvent moves the event at index from to index to and saves the order.
// Before a build the draft follows at once; after, the new order waits for
// a rebuild, which the section offers.
func (v *hscView) moveEvent(from, to int) {
	o := v.order
	if to < 0 || to >= len(o.events) || from == to {
		return
	}
	ev := o.events[from]
	rest := append(append([]hsc.Event(nil), o.events[:from]...), o.events[from+1:]...)
	o.events = append(append(append([]hsc.Event(nil), rest[:to]...), ev), rest[to:]...)
	ids := make([]int, len(o.events))
	for i, e := range o.events {
		ids[i] = e.ID
	}
	v.settings.EventOrder = ids
	v.orderChanged()
	o.list.Select(to)
}

// resetEventOrder goes back to RC's event order.
func (v *hscView) resetEventOrder() {
	if len(v.settings.EventOrder) == 0 {
		return
	}
	v.settings.EventOrder = nil
	v.orderChanged()
	v.order.list.UnselectAll()
}

// orderChanged saves a new event order and redraws what follows it.
func (v *hscView) orderChanged() {
	if v.placed() {
		v.order.changed = true
	}
	v.save()
	v.fillEventOrder()
}

// eventRounds describes each class's races by round, in race order:
// "4 Heats, 2 Semi Finals, Final"; "1 race" for a race with no round.
func eventRounds(races []hsc.Race) map[string]string {
	type count struct {
		kinds []string
		n     map[string]int
	}
	by := map[string]*count{}
	for _, r := range races {
		c := by[r.Class]
		if c == nil {
			c = &count{n: map[string]int{}}
			by[r.Class] = c
		}
		k := hsc.RoundBase(r.Flight)
		if c.n[k] == 0 {
			c.kinds = append(c.kinds, k)
		}
		c.n[k]++
	}
	out := map[string]string{}
	for class, c := range by {
		var parts []string
		for _, k := range c.kinds {
			switch n := c.n[k]; {
			case k == "":
				parts = append(parts, racesText(n))
			case n == 1:
				parts = append(parts, k)
			default:
				parts = append(parts, fmt.Sprintf("%d %s", n, plural(k)))
			}
		}
		out[class] = strings.Join(parts, ", ")
	}
	return out
}
