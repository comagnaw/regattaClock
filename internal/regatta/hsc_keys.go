package regatta

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/hsc"
)

// draftList is the Draft tab's race list, moved by the arrow keys: Up and
// Down choose the race above or below (skipping breaks), keeping the lane;
// Left and Right choose the lane beside, the race block being lane 0. Tab
// and Shift+Tab leave the list for the buttons, as Fyne's focus order does.
type draftList struct {
	widget.List
	onKey func(*fyne.KeyEvent) bool // true when the key was taken
}

func newDraftList(length func() int, create func() fyne.CanvasObject, update func(widget.ListItemID, fyne.CanvasObject)) *draftList {
	l := &draftList{}
	l.Length, l.CreateItem, l.UpdateItem = length, create, update
	l.ExtendBaseWidget(l)
	return l
}

// TypedKey hands the arrow keys to onKey. Space is dropped: the list's own
// Space chooses its keyboard highlight, which could be a row other than
// the race chosen.
func (l *draftList) TypedKey(k *fyne.KeyEvent) {
	if l.onKey != nil && l.onKey(k) {
		return
	}
	if k.Name == fyne.KeySpace {
		return
	}
	l.List.TypedKey(k)
}

// draftKey moves the Draft tab's choice for an arrow key.
func (v *hscView) draftKey(k *fyne.KeyEvent) bool {
	switch k.Name {
	case fyne.KeyUp, fyne.KeyDown:
		step := 1
		if k.Name == fyne.KeyUp {
			step = -1
		}
		v.stepRace(step)
		return true
	case fyne.KeyLeft, fyne.KeyRight:
		if v.draftRaceNum == 0 {
			v.stepRace(1) // nothing chosen yet: the first race
			return true
		}
		lane := v.draftLane + 1
		if k.Name == fyne.KeyLeft {
			lane = v.draftLane - 1
		}
		if lane >= 0 && lane <= hsc.Lanes {
			v.selectLane(v.draftRaceNum, lane)
		}
		return true
	}
	return false
}

// stepRace chooses the race step rows above (-1) or below (+1) the chosen
// one, past any break, keeping the chosen lane; with none chosen, the first
// race in the list.
func (v *hscView) stepRace(step int) {
	i := v.rowOf(v.draftRaceNum)
	if i < 0 {
		i, step = -1, 1
	}
	for j := i + step; j >= 0 && j < len(v.draftRows); j += step {
		if r := v.draftRows[j].race; r != nil {
			lane := v.draftLane
			if i < 0 {
				lane = 0
			}
			v.scrollToRace(r.Number)
			v.draftLane = lane
			v.followEvent(r.Class)
			v.draftRunning.Refresh()
			v.refreshEditBar()
			return
		}
	}
}

// focusDraft gives the race list the keyboard, so the arrow keys move the
// choice after a click on a lane or a race.
func (v *hscView) focusDraft() {
	if c := v.r.window.Canvas(); c != nil && v.draftRunning != nil {
		c.Focus(v.draftRunning)
	}
}
