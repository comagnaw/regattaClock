package hsc

import (
	"slices"
	"testing"
	"time"
)

var resyncTime = time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)

// resyncRegatta: W-1x (6 boats, 101-106), M-2x (3 boats, 201-203), W-8+ (2
// boats, 301-302).
func resyncRegatta() Regatta {
	return Regatta{Name: "Sync", Events: []Event{event(1, "W-1x", 6, 100), event(2, "M-2x", 3, 200), event(3, "W-8+", 2, 300)}}
}

func kinds(cs []Change) []ChangeKind {
	var out []ChangeKind
	for _, c := range cs {
		out = append(out, c.Kind)
	}
	return out
}

func cloneRegatta(r Regatta) Regatta {
	r.Events = cloneEvents(r.Events)
	return r
}

// Changes finds each kind of difference, entry by entry.
func TestChanges(t *testing.T) {
	f := NewFile("1", resyncRegatta(), resyncTime)
	next := cloneRegatta(f.Regatta)
	next.Name = "Sync 2027"
	next.Events[0].Entries = append(next.Events[0].Entries, Entry{ID: 107, EventID: 1, School: "Ridgeway", Stroke: "K. Lake"}) // added
	next.Events[0].Entries[1].Scratched = true                                                                                 // 102 withdrawn
	next.Events[0].Entries[2].Stroke = "N. Ewe"                                                                                // 103 stroke
	next.Events[0].Entries[3].Boat = "B"                                                                                       // 104 letter
	next.Events[0].Entries[4].Crew = []int{9}                                                                                  // 105 crew
	moved := next.Events[1].Entries[0]                                                                                         // 201 moves to W-8+
	moved.EventID = 3
	next.Events[1].Entries = next.Events[1].Entries[1:]
	next.Events[2].Entries = append(next.Events[2].Entries, moved)
	next.Events[1].Entries[0].School = "Hill Crest"             // 202 school
	next.Events[2].Entries = next.Events[2].Entries[1:]         // 301 gone
	next.Events = append(next.Events, event(4, "M-4x", 2, 400)) // event added
	got := f.Changes(next)
	want := []ChangeKind{ChangeRegatta, ChangeWithdrawn, ChangeStroke, ChangeBoat, ChangeCrew, ChangeAdded, ChangeSchool, ChangeMoved, ChangeEventAdded, ChangeWithdrawn}
	if !slices.Equal(kinds(got), want) {
		t.Errorf("kinds = %v\nwant    %v", kinds(got), want)
	}
	if c := got[7]; c.EntryID != 201 || c.Was != "M-2x" || c.Now != "W-8+" {
		t.Errorf("moved = %+v", c)
	}
	// An event gone entirely.
	next = cloneRegatta(f.Regatta)
	next.Events = next.Events[:2]
	if got := f.Changes(next); len(got) != 1 || got[0].Kind != ChangeEventGone || got[0].EventID != 3 {
		t.Errorf("event gone = %+v", got)
	}
	if got := f.Changes(cloneRegatta(f.Regatta)); len(got) != 0 {
		t.Errorf("no change = %+v", got)
	}
}

// keptFile is a built draft the HSC has edited by hand, with a ranking, a
// mark and a write-in.
func keptFile(t *testing.T) *File {
	t.Helper()
	f := NewFile("1", resyncRegatta(), resyncTime)
	f.Settings.Split = SplitHeats
	f.Settings.Seeds = map[int]int{101: 1}
	f.Settings.Exhibition = map[int]bool{103: true}
	if _, err := f.AddWriteIn(2, "Ridgeway", "W. In", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := f.Build(nil, resyncTime); err != nil {
		t.Fatal(err)
	}
	f.Placed.Auto, f.Placed.Edited = false, true
	if err := f.MoveRace(1, 2); err != nil { // a hand edit
		t.Fatal(err)
	}
	return f
}

// Accepted changes reach a kept draft without undoing the HSC's work: an
// added entry waits in Unplaced, a withdrawn one is left off, a moved one
// waits in Unplaced, a new stroke is written; an unaccepted change stays as
// it was and is offered again.
func TestResyncKeptDraft(t *testing.T) {
	f := keptFile(t)
	order := []string{f.Placed.Races[0].Class, f.Placed.Races[1].Class}
	next := cloneRegatta(f.Regatta)
	next.Events[0].Entries = append(next.Events[0].Entries, Entry{ID: 107, EventID: 1, School: "New School", Stroke: "K. Lake"})
	next.Events[0].Entries[1].Scratched = true   // 102
	next.Events[0].Entries[2].Stroke = "N. Ewe"  // 103
	next.Events[1].Entries[2].School = "Renamed" // 203: not accepted
	changes := f.Changes(next)
	var accepted []Change
	for _, c := range changes {
		if c.Kind != ChangeSchool {
			accepted = append(accepted, c)
		}
	}
	f.Resync(next, accepted, nil, resyncTime.Add(time.Hour))

	if got := []string{f.Placed.Races[0].Class, f.Placed.Races[1].Class}; !slices.Equal(got, order) {
		t.Errorf("hand-edited order lost: %v, want %v", got, order)
	}
	if len(f.Placed.Unplaced) != 1 || f.Placed.Unplaced[0].EntryID != 107 {
		t.Errorf("unplaced = %+v", f.Placed.Unplaced)
	}
	f.eachLane(102, func(*Lane) { t.Error("the withdrawn entry is still placed") })
	f.eachLane(103, func(l *Lane) {
		if l.Rower != "N. Ewe" {
			t.Errorf("stroke = %q", l.Rower)
		}
	})
	if f.Settings.Seeds[101] != 1 || !f.Settings.Exhibition[103] || len(f.Settings.WriteIns) != 1 {
		t.Error("rankings, marks or write-ins lost")
	}
	if !f.Downloaded.Equal(resyncTime.Add(time.Hour)) {
		t.Errorf("downloaded = %v", f.Downloaded)
	}
	if twice, missing := f.Check(); len(twice)+len(missing) != 0 {
		t.Errorf("check: twice %v missing %v", twice, missing)
	}
	// The school change wasn't accepted: offered again.
	if again := f.Changes(next); len(again) != 1 || again[0].Kind != ChangeSchool {
		t.Errorf("offered again = %+v", again)
	}
}

// A moved entry leaves its old race for Unplaced, filed under its new
// event; an event gone leaves its entries off.
func TestResyncMovedAndGone(t *testing.T) {
	f := keptFile(t)
	next := cloneRegatta(f.Regatta)
	moved := next.Events[1].Entries[0] // 201 to W-1x
	moved.EventID = 1
	next.Events[1].Entries = next.Events[1].Entries[1:]
	next.Events[0].Entries = append(next.Events[0].Entries, moved)
	next.Events = next.Events[:2] // W-8+ gone
	f.Resync(next, f.Changes(next), nil, resyncTime)
	if len(f.Placed.Unplaced) != 1 || f.Placed.Unplaced[0].EntryID != 201 {
		t.Errorf("unplaced = %+v", f.Placed.Unplaced)
	}
	for _, id := range []int{301, 302} {
		f.eachLane(id, func(*Lane) { t.Errorf("entry %d of a gone event still placed", id) })
	}
	if twice, missing := f.Check(); len(twice)+len(missing) != 0 {
		t.Errorf("check: twice %v missing %v", twice, missing)
	}
}

// An event growing from 6 to 8 boats needs two heats and a Final: it is a
// format change until re-dealt, and the re-deal gives it those races where
// its Final was, every other race and the break left as they were.
func TestResyncFormatChange(t *testing.T) {
	f := keptFile(t)
	f.Settings.Breaks = []Gap{{After: 2, Minutes: 30}}
	others := []string{}
	for _, r := range f.Placed.Races {
		if r.Class != "W-1x" {
			others = append(others, r.Class+" "+r.Flight)
		}
	}
	if fcs := f.FormatChanges(nil); len(fcs) != 0 {
		t.Fatalf("format changes before any re-sync = %+v", fcs)
	}
	next := cloneRegatta(f.Regatta)
	for _, id := range []int{107, 108} {
		next.Events[0].Entries = append(next.Events[0].Entries, Entry{ID: id, EventID: 1, School: "Late", Stroke: "L. Ate"})
	}
	f.Resync(next, f.Changes(next), nil, resyncTime)
	fcs := f.FormatChanges(nil)
	if len(fcs) != 1 || fcs[0].Class != "W-1x" || !slices.Equal(fcs[0].Has, []string{"Final"}) || !slices.Equal(fcs[0].Needs, []string{"Heat 1", "Heat 2", "Final"}) {
		t.Fatalf("format changes = %+v", fcs)
	}
	at := -1
	for i, r := range f.Placed.Races {
		if r.Class == "W-1x" {
			at = i
		}
	}
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	var w []string
	var rest []string
	for i, r := range f.Placed.Races {
		if r.Class == "W-1x" {
			w = append(w, r.Flight)
			if r.Flight == "Heat 1" && i != at {
				t.Errorf("Heat 1 at %d, want %d (the old Final's place)", i, at)
			}
		} else {
			rest = append(rest, r.Class+" "+r.Flight)
		}
	}
	if !slices.Equal(w, []string{"Heat 1", "Heat 2", "Final"}) || !slices.Equal(rest, others) {
		t.Errorf("W-1x races %v, others %v (want %v)", w, rest, others)
	}
	if len(f.Placed.Unplaced) != 0 || len(f.FormatChanges(nil)) != 0 {
		t.Errorf("after the re-deal: unplaced %+v, format changes %+v", f.Placed.Unplaced, f.FormatChanges(nil))
	}
	if twice, missing := f.Check(); len(twice)+len(missing) != 0 {
		t.Errorf("check: twice %v missing %v", twice, missing)
	}
	if len(f.Settings.Breaks) != 1 {
		t.Errorf("breaks = %+v", f.Settings.Breaks)
	}
}

// An event the HSC split by hand, its size unchanged, is no format change.
func TestHandSplitIsNoFormatChange(t *testing.T) {
	f := keptFile(t)
	if _, err := f.AddRace(1, "W-1x", "Heat 2"); err != nil {
		t.Fatal(err)
	}
	if fcs := f.FormatChanges(nil); len(fcs) != 0 {
		t.Errorf("format changes = %+v", fcs)
	}
}

// A draft that follows its settings takes the changes into its download,
// and is built again from it by the caller.
func TestResyncAutoDraft(t *testing.T) {
	f := NewFile("1", resyncRegatta(), resyncTime)
	f.Settings.Split = SplitFlights
	if err := f.Build(nil, resyncTime); err != nil {
		t.Fatal(err)
	}
	f.Placed.Auto = true // the window marks a build that follows the settings
	next := cloneRegatta(f.Regatta)
	next.Events[1].Entries = append(next.Events[1].Entries, Entry{ID: 204, EventID: 2, School: "New", Stroke: "N. Ew"})
	f.Resync(next, f.Changes(next), nil, resyncTime)
	if len(f.Placed.Unplaced) != 0 {
		t.Errorf("an auto draft got Unplaced boats: %+v", f.Placed.Unplaced)
	}
	if err := f.Build(nil, resyncTime); err != nil {
		t.Fatal(err)
	}
	found := false
	f.eachLane(204, func(*Lane) { found = true })
	if !found {
		t.Error("the new entry isn't placed after the build")
	}
}
