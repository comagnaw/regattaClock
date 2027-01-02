package regatta

import (
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
)

// Tightest first, then by race; the close filter keeps pairs under twice
// the hot dock time.
func TestHotDockRows(t *testing.T) {
	all := []hsc.HotDock{
		{First: 1, Second: 4, Minutes: 90},
		{First: 2, Second: 3, Minutes: 30},
		{First: 1, Second: 2, Minutes: 30},
		{First: 3, Second: 5, Minutes: 79},
	}
	pairs := func(ls []hsc.HotDock) [][2]int {
		var out [][2]int
		for _, l := range ls {
			out = append(out, [2]int{l.First, l.Second})
		}
		return out
	}
	if got, want := pairs(hotDockRows(all, false, 40)), [][2]int{{1, 2}, {2, 3}, {3, 5}, {1, 4}}; !reflect.DeepEqual(got, want) {
		t.Errorf("every pair = %v, want %v", got, want)
	}
	if got, want := pairs(hotDockRows(all, true, 40)), [][2]int{{1, 2}, {2, 3}, {3, 5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("close = %v, want %v", got, want)
	}
}

// pairButtons are the window's pair lines.
func pairButtons(v *hscView) []*widget.Button {
	var out []*widget.Button
	for _, o := range v.hotDocks.list.Objects {
		if b, ok := o.(*widget.Button); ok {
			out = append(out, b)
		}
	}
	return out
}

// The window lists the draft's links, follows edits, selects a race on a
// click, and closes with the regatta.
func TestHSCHotDocksWindow(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	entry := func(id, event int, school string, crew ...int) hsc.Entry {
		return hsc.Entry{ID: id, EventID: event, School: school, Stroke: "R. Rower", Crew: crew}
	}
	v.loaded("992", hsc.Regatta{Name: "Doubles", Events: []hsc.Event{
		{ID: 1, Class: "M-1x", Entries: []hsc.Entry{entry(101, 1, "Lakeside", 7), entry(102, 1, "Hillview", 9)}},
		{ID: 2, Class: "M-2x", Entries: []hsc.Entry{entry(201, 2, "Lakeside", 7, 70)}},
		{ID: 3, Class: "W-1x", Entries: []hsc.Entry{entry(301, 3, "Lakeside", 8)}},
		{ID: 4, Class: "W-2x", Entries: []hsc.Entry{entry(401, 4, "Lakeside", 8, 80), entry(402, 4, "Hillview", 9, 90)}},
	}})
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	if v.draft == nil || len(v.draft.Links) != 3 {
		t.Fatalf("links = %+v, want 3 (7: M-1x/M-2x, 8: W-1x/W-2x, 9: M-1x/W-2x)", v.draft)
	}

	v.openHotDocks()
	if v.hotDocks == nil {
		t.Fatal("no window")
	}
	need := v.settings.HotDockMinutes()
	want := hotDockRows(v.draft.Links, true, need)
	got := pairButtons(v)
	if len(got) != len(want) {
		t.Fatalf("%d rows, want %d", len(got), len(want))
	}
	if got[0].Text != hotDockPairText(v.draft, want[0], need) {
		t.Errorf("first row %q", got[0].Text)
	}
	if !strings.Contains(v.hotDocks.count.Text, "3 pairs") {
		t.Errorf("count = %q", v.hotDocks.count.Text)
	}
	v.hotDocks.close.SetChecked(false)
	if n := len(pairButtons(v)); n != 3 {
		t.Errorf("every pair: %d rows, want 3", n)
	}

	// Amber under the hot dock time, quiet past it.
	v.settings.HotDock = 1
	v.preview()
	for _, b := range pairButtons(v) {
		if b.Importance == widget.WarningImportance {
			t.Errorf("%q amber with a 1-minute hot dock time", b.Text)
		}
	}
	v.settings.HotDock = 0
	v.preview()

	// A click selects the pair's first race.
	first := hotDockRows(v.draft.Links, false, need)[0].First
	test.Tap(pairButtons(v)[0])
	if v.draftRaceNum != first {
		t.Errorf("selected race %d, want %d", v.draftRaceNum, first)
	}

	// An edit moves the races: the window follows.
	before := append([]hsc.HotDock(nil), v.draft.Links...)
	v.applyEdit(func(f *hsc.File) error { return f.MoveRace(1, len(f.Placed.Races)) }, 1, 0)
	v.preview()
	if n := len(pairButtons(v)); n != 3 {
		t.Errorf("after a move: %d rows, want 3", n)
	}
	if reflect.DeepEqual(v.draft.Links, before) {
		t.Error("links didn't follow the move")
	}

	// Opening again keeps the one window; a new regatta closes it.
	h := v.hotDocks
	v.openHotDocks()
	if v.hotDocks != h {
		t.Error("a second window opened")
	}
	r.freshHSC()
	if v.hotDocks != nil {
		t.Error("the window stayed open after the regatta closed")
	}
}
