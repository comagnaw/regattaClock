package hsc

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// titles is each race as "class round", in race order.
func titles(d Draft) []string {
	var out []string
	for _, r := range d.Races {
		out = append(out, fmt.Sprintf("%s %s", r.Class, r.Flight))
	}
	return out
}

// indexOf is the race order place of the race titled t, or -1.
func indexOf(d Draft, t string) int {
	for i, s := range titles(d) {
		if s == t {
			return i
		}
	}
	return -1
}

// Small boats first: 1x, then 2x, then 8+, whatever RC's order; the women's
// and men's events of a class side by side, in RC's order.
func TestLayoutSmallFirst(t *testing.T) {
	r := Regatta{Events: []Event{
		event(1, "W-8+", 3, 100), event(2, "M-1x", 3, 200), event(3, "W-2x", 3, 300), event(4, "W-1x", 3, 400),
	}}
	d, err := Build(r, Options{Layout: LayoutSmallFirst})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"M-1x ", "W-1x ", "W-2x ", "W-8+ "}
	if got := titles(d); !reflect.DeepEqual(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
	for i, r := range d.Races {
		if r.Number != i+1 {
			t.Errorf("race %d numbered %d", i+1, r.Number)
		}
	}
	// RegattaCentral order, the default, is RC's event order.
	d, _ = Build(r, Options{})
	if got := titles(d); !reflect.DeepEqual(got, []string{"W-8+ ", "M-1x ", "W-2x ", "W-1x "}) {
		t.Errorf("RC order = %q", got)
	}
}

// With heats, a round starts at least the recovery time after every race
// of the round feeding it; other races fill the time between.
func TestLayoutRecovery(t *testing.T) {
	r := Regatta{Events: []Event{
		event(1, "W-1x", 8, 100), // two heats and a final
		event(2, "M-1x", 3, 200), event(3, "W-2x", 3, 300), event(4, "M-2x", 3, 400), event(5, "W-4x", 3, 500),
	}}
	opts := Options{Heats: true, Layout: LayoutSmallFirst, FirstStart: "08:00", Center: 10 * time.Minute, Recovery: 30 * time.Minute}
	d, err := Build(r, opts)
	if err != nil {
		t.Fatal(err)
	}
	heat2, final := indexOf(d, "W-1x Heat 2"), indexOf(d, "W-1x Final")
	if heat2 < 0 || final < 0 {
		t.Fatalf("races = %q", titles(d))
	}
	if final-heat2 < 3 { // 10-minute center: 30 minutes is three races
		t.Errorf("final %d races after heat 2, want at least 3: %q", final-heat2, titles(d))
	}
	if len(d.Notes.Recovery) != 0 {
		t.Errorf("recovery gaps = %+v", d.Notes.Recovery)
	}
	// RegattaCentral order doesn't move races: a long recovery is reported.
	opts.Layout, opts.Recovery = LayoutRC, 90*time.Minute
	d, _ = Build(r, opts)
	if len(d.Notes.Recovery) == 0 {
		t.Errorf("no recovery gap in RC order: %q", titles(d))
	}
}

// A Petite Final races immediately before its Final.
func TestLayoutPetiteBeforeFinal(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "W-1x", 10, 100), event(2, "M-1x", 3, 200), event(3, "W-2x", 3, 300)}}
	d, err := Build(r, Options{Heats: true, PetiteFinals: true, Layout: LayoutLongestFirst,
		FirstStart: "08:00", Center: 10 * time.Minute, Recovery: 20 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	petite, final := indexOf(d, "W-1x Petite Final"), indexOf(d, "W-1x Grand Final")
	if petite < 0 || final != petite+1 {
		t.Errorf("petite %d, final %d: %q", petite, final, titles(d))
	}
}

// Longest events first: the event with semi-finals starts each round, its
// rounds in order.
func TestLayoutLongestFirst(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "M-1x", 3, 100), event(2, "W-8+", 20, 200), event(3, "W-1x", 8, 300)}}
	d, err := Build(r, Options{Heats: true, Layout: LayoutLongestFirst, FirstStart: "08:00",
		Center: 10 * time.Minute, Recovery: 30 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	got := titles(d)
	if got[0] != "W-8+ Heat 1" {
		t.Errorf("first race = %q, want W-8+ Heat 1: %q", got[0], got)
	}
	if !(indexOf(d, "W-8+ Heat 4") < indexOf(d, "W-8+ Semi Final 1") && indexOf(d, "W-8+ Semi Final 2") < indexOf(d, "W-8+ Final")) {
		t.Errorf("W-8+ rounds out of order: %q", got)
	}
	// Round by round: the rest of the first round small to large (the 1x
	// pair in RC's order, M-1x first), then the semi-finals, then the
	// finals.
	want := []string{"W-8+ Heat 1", "W-8+ Heat 2", "W-8+ Heat 3", "W-8+ Heat 4", "M-1x Final", "W-1x Heat 1", "W-1x Heat 2",
		"W-8+ Semi Final 1", "W-8+ Semi Final 2", "W-1x Final", "W-8+ Final"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order =\n%q\nwant\n%q", got, want)
	}
}

// Two races sharing a rower start at least the hot-dock time apart, though
// the layout would put them side by side.
func TestLayoutHotDock(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "M-1x", 3, 100), event(2, "M-2x", 3, 200), event(3, "W-8+", 3, 300), event(4, "W-4x", 3, 400)}}
	r.Events[0].Entries[0].Crew = []int{7}
	r.Events[1].Entries[0].Crew = []int{7, 8}
	opts := Options{Layout: LayoutSmallFirst, FirstStart: "08:00", Center: 10 * time.Minute, HotDock: 15 * time.Minute}
	d, err := Build(r, opts)
	if err != nil {
		t.Fatal(err)
	}
	if one, two := indexOf(d, "M-1x "), indexOf(d, "M-2x "); two-one < 2 {
		t.Errorf("M-1x at %d, M-2x at %d: %q", one, two, titles(d))
	}
	if len(d.Notes.HotDocks) != 0 {
		t.Errorf("hot docks = %+v", d.Notes.HotDocks)
	}
}

// Breaks stay after race numbers: the race after a break is whichever the
// layout put there, timed after it.
func TestLayoutBreaksStay(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "W-8+", 3, 100), event(2, "M-1x", 3, 200), event(3, "W-1x", 3, 300)}}
	d, err := Build(r, Options{Layout: LayoutSmallFirst, FirstStart: "08:00", Center: 10 * time.Minute,
		Breaks: []Break{{After: 1, Length: 30 * time.Minute}}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Races[0].Class != "M-1x" || d.Races[1].Time != "08:40" || len(d.Breaks) != 1 || d.Breaks[0].After != 1 {
		t.Errorf("races %q at %s, breaks %+v", titles(d), d.Races[1].Time, d.Breaks)
	}
}

// The recovery check reads rounds from the races' labels, so a hand-edited
// draft is checked too: a final moved next to its heats is reported.
func TestRecoveryGaps(t *testing.T) {
	races := []Race{
		{Number: 1, Class: "W-1x", Flight: "Heat 1"},
		{Number: 2, Class: "W-1x", Flight: "Heat 2"},
		{Number: 3, Class: "W-1x", Flight: "Final"},
		{Number: 4, Class: "M-1x", Flight: "Final"}, // a straight final: nothing feeds it
		{Number: 5, Class: "M-2x", Flight: "Flight 1"},
	}
	o := Options{Heats: true, Center: 10 * time.Minute, Recovery: 25 * time.Minute}
	got := o.recoveryGaps(races)
	want := []RecoveryGap{{Feeder: 1, Race: 3, Minutes: 20}, {Feeder: 2, Race: 3, Minutes: 10}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("gaps = %+v, want %+v", got, want)
	}
	if o.Heats = false; o.recoveryGaps(races) != nil {
		t.Error("gaps with flights")
	}
}

// An event's races in a round race in label order, Heat 1 before Heat 2,
// even when a hot dock holds Heat 1 back.
func TestLayoutLabelOrder(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "M-1x", 3, 100), event(2, "M-2x", 12, 200), event(3, "W-8+", 3, 300), event(4, "W-4x", 3, 400)}}
	r.Events[0].Entries[0].Crew = []int{7}
	r.Events[1].Entries[0].Crew = []int{7} // in M-2x Flight 1
	d, err := Build(r, Options{Layout: LayoutSmallFirst, FirstStart: "08:00", Center: 10 * time.Minute, HotDock: 15 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if one, two := indexOf(d, "M-2x Flight 1"), indexOf(d, "M-2x Flight 2"); one < 0 || one > two {
		t.Errorf("Flight 1 at %d, Flight 2 at %d: %q", one, two, titles(d))
	}
}

// An event's heats race back to back, never with a break between them: a
// break where they'd have fallen moves them after it, and another race
// fills the slot before it.
func TestLayoutBreakKeepsHeatsTogether(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "M-1x", 3, 100), event(2, "W-1x", 8, 200), event(3, "M-2x", 3, 300), event(4, "W-4x", 3, 400)}}
	d, err := Build(r, Options{Heats: true, Layout: LayoutSmallFirst, FirstStart: "08:00", Center: 10 * time.Minute,
		Recovery: 20 * time.Minute, Breaks: []Break{{After: 2, Length: 30 * time.Minute}}})
	if err != nil {
		t.Fatal(err)
	}
	h1, h2 := indexOf(d, "W-1x Heat 1"), indexOf(d, "W-1x Heat 2")
	if h2 != h1+1 || h1 < 2 && h2 >= 2 {
		t.Errorf("heats at %d and %d, the break after race 2: %q", h1+1, h2+1, titles(d))
	}
	if got := titles(d)[:2]; got[1] == "W-1x Heat 1" {
		t.Errorf("first two races %q put Heat 1 before the break", got)
	}
}

// Heats first: every heat before any final - a straight final races with
// the other finals, small to large.
func TestLayoutHeatsFirst(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "M-1x", 3, 100), event(2, "W-1x", 8, 200), event(3, "W-8+", 3, 300), event(4, "M-2x", 8, 400)}}
	d, err := Build(r, Options{Heats: true, Layout: LayoutHeatsFirst, FirstStart: "08:00", Center: 10 * time.Minute, Recovery: 20 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"W-1x Heat 1", "W-1x Heat 2", "M-2x Heat 1", "M-2x Heat 2", "M-1x Final", "W-1x Final", "M-2x Final", "W-8+ Final"}
	if got := titles(d); !reflect.DeepEqual(got, want) {
		t.Errorf("order =\n%q\nwant\n%q", got, want)
	}
	// With flights there are no finals after them: Small boats first.
	small, _ := Build(r, Options{Layout: LayoutSmallFirst})
	heats, _ := Build(r, Options{Layout: LayoutHeatsFirst})
	if !reflect.DeepEqual(titles(small), titles(heats)) {
		t.Errorf("flights: heats first %q, small first %q", titles(heats), titles(small))
	}
}

// A block is checked race by race: a hot dock with an event's second heat,
// not its first, still moves the event's heats later.
func TestLayoutBlockHotDock(t *testing.T) {
	r := Regatta{Events: []Event{
		event(1, "M-1x", 8, 100), // Heat 1, Heat 2
		event(2, "M-2x", 8, 200), // Heat 1, Heat 2
		event(3, "W-4x", 3, 300), event(4, "W-8+", 3, 400),
	}}
	// A rower in M-1x Heat 2 also rows in M-2x Heat 2 (the snake puts entry
	// 102 in Heat 2 and 202 in Heat 2).
	d0, _ := Build(r, Options{Heats: true})
	heat2 := func(d Draft, class string) map[int]bool {
		ids := map[int]bool{}
		for _, race := range d.Races {
			if race.Class == class && race.Flight == "Heat 2" {
				for _, l := range race.Lanes[1:] {
					if l.EntryID != 0 {
						ids[l.EntryID] = true
					}
				}
			}
		}
		return ids
	}
	var a, b int
	for id := range heat2(d0, "M-1x") {
		a = id
	}
	for id := range heat2(d0, "M-2x") {
		b = id
	}
	for ei := range r.Events {
		for k, e := range r.Events[ei].Entries {
			if e.ID == a || e.ID == b {
				r.Events[ei].Entries[k].Crew = []int{7}
			}
		}
	}
	d, err := Build(r, Options{Heats: true, Layout: LayoutHeatsFirst, FirstStart: "08:00", Center: 10 * time.Minute,
		HotDock: 25 * time.Minute, Recovery: 10 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Notes.HotDocks) != 0 {
		t.Errorf("hot docks = %+v in %q", d.Notes.HotDocks, titles(d))
	}
}
