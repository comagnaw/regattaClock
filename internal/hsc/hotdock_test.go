package hsc

import (
	"reflect"
	"testing"
	"time"
)

// hotDockRegatta: person 7 rows in M-1x (entry 11) and M-2x (entry 21);
// person 8 in M-1x (12) and W-4x (31); entries 13 and 32 share a hull.
func hotDockRegatta() Regatta {
	return Regatta{Events: []Event{
		{ID: 1, Class: "M-1x", Entries: []Entry{
			{ID: 11, EventID: 1, School: "A", Crew: []int{7}},
			{ID: 12, EventID: 1, School: "B", Crew: []int{8}},
			{ID: 13, EventID: 1, School: "C", Crew: []int{9}},
		}},
		{ID: 2, Class: "M-2x", Entries: []Entry{{ID: 21, EventID: 2, School: "A", Crew: []int{7, 70}}}},
		{ID: 3, Class: "W-4x", Entries: []Entry{
			{ID: 31, EventID: 3, School: "B", Crew: []int{8, 80}},
			{ID: 32, EventID: 3, School: "C", Crew: []int{90}},
		}},
	}}
}

// Races are 10 minutes apart: M-1x #1, M-2x #2 (10 min later), W-4x #3
// (20 min after #1). With a 15-minute gap, person 7's #1 and #2 are too
// close; person 8's #1 and #3 are not; the hull shared by 13 and 32 is
// flagged at 20 minutes only when the gap is longer.
func TestHotDocks(t *testing.T) {
	r := hotDockRegatta()
	d, err := Build(r, Options{Center: 10 * time.Minute, HotDock: 15 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if want := []HotDock{{First: 1, Second: 2, Minutes: 10, Entries: []int{11, 21}}}; !reflect.DeepEqual(d.Notes.HotDocks, want) {
		t.Errorf("15 min gap = %+v, want %+v", d.Notes.HotDocks, want)
	}
	d, _ = Build(r, Options{Center: 10 * time.Minute, HotDock: 30 * time.Minute, Hulls: []HullPair{{A: 13, B: 32}}})
	// #1/#3 names every crew that needs it: 12 and 31 (person 8), 13 and
	// 32 (the hull) - the boats to move.
	want := []HotDock{{First: 1, Second: 2, Minutes: 10, Entries: []int{11, 21}}, {First: 1, Second: 3, Minutes: 20, Entries: []int{12, 13, 31, 32}}}
	if !reflect.DeepEqual(d.Notes.HotDocks, want) {
		t.Errorf("30 min gap = %+v, want %+v (8's rows and the hull share #1/#3: a person, so not Hull)", d.Notes.HotDocks, want)
	}
	// Only a hull links two races: marked Hull.
	r.Events[0].Entries[1].Crew = nil // person 8 no longer in M-1x
	d, _ = Build(r, Options{Center: 10 * time.Minute, HotDock: 30 * time.Minute, Hulls: []HullPair{{A: 13, B: 32}}})
	if got := d.Notes.HotDocks[1]; !got.Hull || got.First != 1 || got.Second != 3 {
		t.Errorf("hull only = %+v", got)
	}
	// A break widens the gap; a scratched boat doesn't race.
	d, _ = Build(r, Options{Center: 10 * time.Minute, HotDock: 15 * time.Minute, Breaks: []Break{{After: 1, Length: 10 * time.Minute}}})
	if len(d.Notes.HotDocks) != 0 {
		t.Errorf("after a break = %+v", d.Notes.HotDocks)
	}
	d, _ = Build(r, Options{Center: 10 * time.Minute, HotDock: 15 * time.Minute, Scratched: map[int]bool{21: true}})
	if len(d.Notes.HotDocks) != 0 {
		t.Errorf("with 21 scratched = %+v", d.Notes.HotDocks)
	}
}

// The placed draft finds hot docks too, after a hand edit moves races
// apart; the settings' gap applies.
func TestHotDocksOnThePlacedDraft(t *testing.T) {
	f := NewFile("1", hotDockRegatta(), time.Now())
	f.Settings.Split = SplitFlights
	f.Settings.Center = 10
	f.Settings.HotDock = 15
	if err := f.Build(nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := mustDraft(t, f).Notes.HotDocks; len(got) != 1 || got[0].First != 1 || got[0].Second != 2 {
		t.Fatalf("built = %+v", got)
	}
	// M-2x to #3, 20 min after #1: person 7 is clear - but W-4x comes up
	// to #2, 10 min after #1, and person 8 rows in both.
	if err := f.MoveRace(2, 3); err != nil {
		t.Fatal(err)
	}
	d := mustDraft(t, f)
	if got := d.Notes.HotDocks; len(got) != 1 || got[0].First != 1 || got[0].Second != 2 || d.Races[1].Class != "W-4x" {
		t.Errorf("after moving M-2x later = %+v (race 2 %s)", got, d.Races[1].Class)
	}
	if (Settings{}).HotDockMinutes() != DefaultHotDock {
		t.Error("default gap")
	}
}

// Every link is kept in Draft.Links, however far apart and with no hot
// dock time; Notes.HotDocks are only those too close. A scratched boat
// links nothing.
func TestLinks(t *testing.T) {
	r := hotDockRegatta()
	hulls := []HullPair{{A: 13, B: 32}}
	all := []HotDock{{First: 1, Second: 2, Minutes: 10, Entries: []int{11, 21}}, {First: 1, Second: 3, Minutes: 20, Entries: []int{12, 13, 31, 32}}}
	for _, gap := range []time.Duration{0, 15 * time.Minute} {
		d, err := Build(r, Options{Center: 10 * time.Minute, HotDock: gap, Hulls: hulls})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(d.Links, all) {
			t.Errorf("gap %v: links = %+v, want %+v", gap, d.Links, all)
		}
		if want := map[time.Duration]int{0: 0, 15 * time.Minute: 1}[gap]; len(d.Notes.HotDocks) != want {
			t.Errorf("gap %v: %d hot docks, want %d", gap, len(d.Notes.HotDocks), want)
		}
	}
	// Only the hull: marked Hull.
	r.Events[0].Entries[1].Crew = nil
	d, _ := Build(r, Options{Center: 10 * time.Minute, Hulls: hulls})
	if len(d.Links) != 2 || !d.Links[1].Hull {
		t.Errorf("hull only: links = %+v", d.Links)
	}
	d, _ = Build(r, Options{Center: 10 * time.Minute, Scratched: map[int]bool{21: true}})
	if len(d.Links) != 0 {
		t.Errorf("with 21 scratched (and no hulls): links = %+v", d.Links)
	}
}

// A kept draft's links follow its races as they are moved.
func TestLinksInAKeptDraft(t *testing.T) {
	f := NewFile("999", hotDockRegatta(), fileTime)
	f.Settings.Split, f.Settings.FirstStart = SplitFlights, "08:00"
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	f.Placed.Auto = false
	before := len(mustDraft(t, f).Links)
	if before == 0 {
		t.Fatal("no links in the draft")
	}
	if err := f.MoveRace(1, len(f.Placed.Races)); err != nil {
		t.Fatal(err)
	}
	d := mustDraft(t, f)
	if len(d.Links) != before {
		t.Errorf("after the move: %d links, want %d", len(d.Links), before)
	}
	for _, l := range d.Links {
		if l.First >= l.Second {
			t.Errorf("link %+v: First isn't the earlier race", l)
		}
	}
}
