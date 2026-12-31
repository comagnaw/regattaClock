package hsc

import (
	"reflect"
	"testing"
	"time"
)

// writeInFile is a built draft of two events: W-1x (entries 101-103) and
// M-2x (201-202).
func writeInFile(t *testing.T) *File {
	t.Helper()
	f := NewFile("1", Regatta{Name: "Write", Events: []Event{event(1, "W-1x", 3, 100), event(2, "M-2x", 2, 200)}}, time.Now())
	f.Settings.Split = SplitFlights
	return f
}

// boats is every entry id placed in the draft, in race order.
func boats(d Draft) []int {
	var out []int
	for _, r := range d.Races {
		for _, l := range r.Lanes[1:] {
			if l.EntryID != 0 {
				out = append(out, l.EntryID)
			}
		}
	}
	return out
}

// A write-in joins its event after RC's entries, with a negative id, and is
// placed like any crew.
func TestWriteInJoinsTheDraft(t *testing.T) {
	f := writeInFile(t)
	id, err := f.AddWriteIn(1, " Ridgeway ", "K. Lake", "b", nil)
	if err != nil || id != -1 || !IsWriteIn(id) {
		t.Fatalf("id = %d, %v", id, err)
	}
	if id2, _ := f.AddWriteIn(1, "Hillview", "", "", nil); id2 != -2 {
		t.Errorf("second id = %d, want -2", id2)
	}
	ev := f.Entries().Events[0]
	if last := ev.Entries[len(ev.Entries)-2]; last.ID != -1 || last.School != "Ridgeway" || last.Boat != "B" {
		t.Errorf("joined entry = %+v", last)
	}
	if len(f.Regatta.Events[0].Entries) != 3 {
		t.Error("the write-in reached RC's download")
	}
	if err := f.Build(nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	d, _ := f.Draft(nil)
	got := boats(d)
	if !contains(got, -1) || !contains(got, -2) {
		t.Errorf("placed = %v", got)
	}
	if twice, missing := f.Check(); len(twice)+len(missing) != 0 {
		t.Errorf("check: twice %v missing %v", twice, missing)
	}
	if _, err := f.AddWriteIn(9, "X", "", "", nil); err != ErrNoEvent {
		t.Errorf("unknown event = %v", err)
	}
	if _, err := f.AddWriteIn(1, "  ", "", "", nil); err == nil {
		t.Error("a write-in without a school")
	}
}

// On a hand-edited draft a new write-in goes to Unplaced, the edits kept;
// placed from there, the draft checks out.
func TestWriteInOnAKeptDraft(t *testing.T) {
	f := writeInFile(t)
	if err := f.Build(nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	f.Placed.Auto = false // kept: edited by hand
	before := f.Placed.Races
	id, _ := f.AddWriteIn(2, "Ridgeway", "K. Lake", "", nil)
	if !reflect.DeepEqual(f.Placed.Races, before) || len(f.Placed.Unplaced) != 1 || f.Placed.Unplaced[0].EntryID != id {
		t.Fatalf("unplaced = %+v", f.Placed.Unplaced)
	}
	if _, missing := f.Check(); len(missing) != 0 {
		t.Errorf("an unplaced write-in counted missing: %v", missing)
	}
	if err := f.Place(0, Spot{Race: 2, Lane: 1}); err != nil {
		t.Fatal(err)
	}
	if l := f.Placed.Races[1].Lanes[1]; l.EntryID != id || l.School != "Ridgeway" || l.Rower != "K. Lake" {
		t.Errorf("placed lane = %+v", l)
	}
}

// Editing a write-in changes it where it is placed; removing it clears its
// lane, ranking and marks.
func TestWriteInEditAndRemove(t *testing.T) {
	f := writeInFile(t)
	id, _ := f.AddWriteIn(1, "Ridgeway", "K. Lake", "", nil)
	f.Settings.Split = SplitHeats
	f.Settings.Seeds = map[int]int{id: 1}
	f.Settings.Scratched = map[int]bool{id: true}
	if err := f.Build(nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.EditWriteIn(id, "Hill Crest", "M. Shore", "a", nil); err != nil {
		t.Fatal(err)
	}
	found := false
	f.eachLane(id, func(l *Lane) { found = l.School == "Hill Crest" && l.Rower == "M. Shore" })
	if !found || f.Settings.WriteIns[0].Boat != "A" {
		t.Errorf("edit didn't reach the lane: %+v", f.Settings.WriteIns)
	}
	if err := f.RemoveWriteIn(id); err != nil {
		t.Fatal(err)
	}
	if len(f.Settings.WriteIns) != 0 || f.Settings.Seeds[id] != 0 || f.Settings.Scratched[id] {
		t.Errorf("settings after remove = %+v", f.Settings)
	}
	f.eachLane(id, func(*Lane) { t.Error("the write-in is still placed") })
	if err := f.RemoveWriteIn(id); err == nil {
		t.Error("removed twice")
	}
}

// A write-in RegattaCentral now has too - the same school in the same
// event - is a likely match; a scratched RC entry, or another event, isn't.
func TestWriteInMatches(t *testing.T) {
	f := writeInFile(t)
	a, _ := f.AddWriteIn(1, "lakeside crew", "", "", nil) // W-1x has Lakeside Crew entries
	f.AddWriteIn(2, "Ridgeway", "", "", nil)
	if got := f.WriteInMatches(nil); !reflect.DeepEqual(got, []int{a}) {
		t.Errorf("matches = %v, want [%d]", got, a)
	}
	for i := range f.Regatta.Events[0].Entries {
		f.Regatta.Events[0].Entries[i].Scratched = true
	}
	if got := f.WriteInMatches(nil); len(got) != 0 {
		t.Errorf("matches with RC's entries scratched = %v", got)
	}
}

// Write-ins live in the settings, so a new download - which replaces RC's
// part of the draft - keeps them.
func TestWriteInSurvivesADownload(t *testing.T) {
	f := writeInFile(t)
	id, _ := f.AddWriteIn(1, "Ridgeway", "", "", nil)
	f.Regatta = Regatta{Name: "Write", Events: []Event{event(1, "W-1x", 4, 100), event(2, "M-2x", 2, 200)}}
	if ev := f.Entries().Events[0]; len(ev.Entries) != 5 || ev.Entries[4].ID != id {
		t.Errorf("after a download: %+v", ev.Entries)
	}
}

func contains(ids []int, id int) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// A deleted write-in's id is never given out again: a new write-in with
// the old id would take its ranking, marks and, by the draw, its lane.
func TestWriteInIDsNotReused(t *testing.T) {
	f := writeInFile(t)
	a, _ := f.AddWriteIn(1, "First", "", "", nil)
	if err := f.RemoveWriteIn(a); err != nil {
		t.Fatal(err)
	}
	b, _ := f.AddWriteIn(1, "Second", "", "", nil)
	if b == a || b != -2 {
		t.Errorf("after deleting %d, the next write-in is %d, want -2", a, b)
	}
	c, _ := f.AddWriteIn(2, "Third", "", "", nil)
	if c != -3 {
		t.Errorf("third = %d, want -3", c)
	}
}

// A write-in placed, unplaced from the Draft tab, then deleted leaves
// nothing in Unplaced - no empty crew - and a new write-in is the only
// one waiting.
func TestWriteInUnplacedThenDeleted(t *testing.T) {
	f := writeInFile(t)
	if err := f.Build(nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	f.Placed.Auto = false
	id, _ := f.AddWriteIn(2, "Ridgeway", "K. Lake", "", nil)
	if err := f.Place(0, Spot{Race: 2, Lane: 1}); err != nil {
		t.Fatal(err)
	}
	if err := f.Unplace(Spot{Race: 2, Lane: 1}); err != nil {
		t.Fatal(err)
	}
	if err := f.RemoveWriteIn(id); err != nil {
		t.Fatal(err)
	}
	if len(f.Placed.Unplaced) != 0 {
		t.Fatalf("unplaced after delete = %+v, want none", f.Placed.Unplaced)
	}
	next, _ := f.AddWriteIn(2, "Ridgeway", "K. Lake", "", nil)
	if len(f.Placed.Unplaced) != 1 || f.Placed.Unplaced[0].EntryID != next {
		t.Errorf("unplaced = %+v, want only the new write-in", f.Placed.Unplaced)
	}
}

// A draft saved with an empty crew in Unplaced (left by the old delete)
// opens without it.
func TestLoadDropsEmptyUnplaced(t *testing.T) {
	f := writeInFile(t)
	if err := f.Build(nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	f.Placed.Unplaced = []Lane{{}, {EntryID: 101, School: "Lakeside Crew"}}
	path := t.TempDir() + "/d.hsc.json"
	if err := f.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	g, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Placed.Unplaced) != 1 || g.Placed.Unplaced[0].EntryID != 101 {
		t.Errorf("unplaced = %+v, want the empty one dropped", g.Placed.Unplaced)
	}
}
