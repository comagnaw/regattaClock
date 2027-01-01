package hsc

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// mergeFile is a regatta whose first three events race alone - 5, 1 and 2
// crews - and fill a race each, followed by singles to give the day some
// length:
//
//	race 1  W-1x  101-105
//	race 2  M-1x  201
//	race 3  W-2x  301, 302
//	race 4+ X-1 .. X-10, one crew each
func mergeFile(t *testing.T, split string) *File {
	return mergeFileOf(t, split, 2)
}

// mergeFileOf is mergeFile with w2x crews in its third event.
func mergeFileOf(t *testing.T, split string, w2x int) *File {
	t.Helper()
	reg := Regatta{Name: "Merge", Date: fileTime, Events: []Event{
		event(1, "W-1x", 5, 100), event(2, "M-1x", 1, 200), event(3, "W-2x", w2x, 300),
	}}
	for i := 1; i <= 10; i++ {
		reg.Events = append(reg.Events, event(3+i, fmt.Sprintf("X-%d", i), 1, 1000*i))
	}
	f := NewFile("999", reg, fileTime)
	f.Settings.Split = split
	f.Settings.FirstStart = "08:00"
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	return f
}

// lanesOf is the lanes holding crews of entry ids from..from+99.
func lanesOf(r Race, from int) []int {
	var out []int
	for l := 1; l <= Lanes; l++ {
		if id := r.Lanes[l].EntryID; id > from && id < from+100 {
			out = append(out, l)
		}
	}
	return out
}

// Your case with flights: 5 + 1 fit in one race; the 2 more don't, so the
// eight are dealt 4 and 4 into Flight 1 and Flight 2. The home event holds
// the centre; the merged-in events go whole, each to the race with more
// room, in the outer lanes.
func TestMergeSplitFlights(t *testing.T) {
	f := mergeFile(t, SplitFlights)
	f.Settings.Breaks = []Gap{{After: 3, Minutes: 15}}
	if p, err := f.PlanMerge(1, 2); err != nil || p.Split || p.Boats != 6 {
		t.Fatalf("plan 1+2 = %+v, %v; want 6 in one race", p, err)
	}
	if err := f.MergeSplit(1, 2, nil); err != nil { // fits: an ordinary merge
		t.Fatal(err)
	}
	// race 1 W-1x + M-1x (6), race 2 W-2x, break after it.
	p, err := f.PlanMerge(1, 2)
	if want := (MergePlan{Boats: 8, Split: true, Sizes: [2]int{4, 4}}); err != nil || p != want {
		t.Fatalf("plan = %+v, %v; want %+v", p, err, want)
	}
	if err := f.MergeSplit(1, 2, nil); err != nil {
		t.Fatal(err)
	}
	a, b := f.Placed.Races[0], f.Placed.Races[1]
	if a.Class != "W-1x" || a.Flight != "Flight 1" || b.Class != "W-1x" || b.Flight != "Flight 2" || a.Boats() != 4 || b.Boats() != 4 {
		t.Errorf("pair = %s %s (%d) / %s %s (%d)", a.Class, a.Flight, a.Boats(), b.Class, b.Flight, b.Boats())
	}
	if got := [2][]int{lanesOf(a, 100), lanesOf(b, 100)}; !reflect.DeepEqual(got, [2][]int{{2, 3, 4}, {3, 4}}) {
		t.Errorf("home lanes = %v, want the centre", got)
	}
	// The 2-boat event goes whole to the race with more room (2), in lanes
	// 2 and 5; the single to the other, in the first outer lane left.
	if got := [2][]int{lanesOf(b, 300), lanesOf(a, 200)}; !reflect.DeepEqual(got, [2][]int{{2, 5}, {5}}) {
		t.Errorf("merged-in lanes: W-2x %v, M-1x %v", got[0], got[1])
	}
	if len(f.Placed.Races) != 12 || f.Placed.Races[2].Class != "X-1" {
		t.Errorf("%d races, race 3 %s; want 12 and X-1 next", len(f.Placed.Races), f.Placed.Races[2].Class)
	}
	if !reflect.DeepEqual(f.Settings.Breaks, []Gap{{After: 2, Minutes: 15}}) {
		t.Errorf("break = %v, want it still after the merged-away race's place", f.Settings.Breaks)
	}
	checkClean(t, f)
}

// Splitting Flight N of an event makes it N and N+1; its later flights
// move up one.
func TestMergeSplitNumberedFlight(t *testing.T) {
	reg := Regatta{Name: "Flights", Date: fileTime, Events: []Event{event(1, "W-1x", 10, 100), event(2, "W-2x", 2, 300)}}
	f := NewFile("999", reg, fileTime)
	f.Settings.Split, f.Settings.FirstStart = SplitFlights, "08:00"
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	if err := f.MergeSplit(1, 3, nil); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range f.Placed.Races {
		got = append(got, fmt.Sprintf("%s %s %d", r.Class, r.Flight, r.Boats()))
	}
	if want := []string{"W-1x Flight 1 4", "W-1x Flight 2 3", "W-1x Flight 3 5"}; !reflect.DeepEqual(got, want) {
		t.Errorf("races = %q, want %q", got, want)
	}
	checkClean(t, f)
}

// With heats the straight Final becomes Heat 1 and Heat 2, and one Final
// for the whole field, filled as Fill From Heats does - Top 3 of each, so
// six from 4 and 4 - goes the recovery time after Heat 2.
func TestMergeSplitHeats(t *testing.T) {
	f := mergeFile(t, SplitHeats)
	f.Settings.Recovery = 60 // the slots below are counted with an hour's recovery
	if err := f.MergeSplit(1, 2, nil); err != nil {
		t.Fatal(err)
	}
	p, err := f.PlanMerge(1, 2)
	if err != nil || !p.Split || !p.Heats || !p.Final {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	if err := f.MergeSplit(1, 2, nil); err != nil {
		t.Fatal(err)
	}
	a, b := f.Placed.Races[0], f.Placed.Races[1]
	if a.Flight != "Heat 1" || b.Flight != "Heat 2" || a.Progression != rule(3, roundFinal, false) || b.Progression != rule(3, roundFinal, false) {
		t.Errorf("heats = %q %q / %q %q", a.Flight, a.Progression, b.Flight, b.Progression)
	}
	// 7 min centers: 60 min after Heat 2 (race 2) is race 11's slot.
	final := f.Placed.Races[10]
	if final.Class != "W-1x" || final.Flight != roundFinal || final.Number != 11 {
		t.Fatalf("race 11 = %s %s #%d, want the W-1x Final", final.Class, final.Flight, final.Number)
	}
	var lanes []string
	for l := 1; l <= Lanes; l++ {
		if ln := final.Lanes[l]; ln.Placeholder {
			lanes = append(lanes, ln.School+" "+ln.Info)
		}
	}
	if len(lanes) != 6 {
		t.Errorf("final lanes = %q, want Top 3 of each heat", lanes)
	}
	if len(f.Placed.Races) != 13 {
		t.Errorf("%d races, want 13", len(f.Placed.Races))
	}
	checkClean(t, f)

	// Neither a heat nor a race of placeholders splits.
	if _, err := f.PlanMerge(final.Number, 3); !errors.Is(err, ErrMergePlaceholders) {
		t.Errorf("a single into the full Final: err = %v, want ErrMergePlaceholders", err)
	}
	g := mergeFile(t, SplitHeats)
	if err := g.SetRaceLabel(1, "W-1x", "Heat 1", ""); err != nil {
		t.Fatal(err)
	}
	if err := g.MergeRaces(1, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := g.PlanMerge(1, 2); !errors.Is(err, ErrMergeRound) {
		t.Errorf("splitting a heat: err = %v, want ErrMergeRound", err)
	}
}

// A race of placeholders isn't split by a merge.
func TestMergeSplitRefusesPlaceholders(t *testing.T) {
	f := mergeFile(t, SplitFlights)
	r := &f.Placed.Races[0]
	r.Lanes[6] = Lane{School: "1st", Info: "Heat 1", Placeholder: true}
	if _, err := f.PlanMerge(1, 3); !errors.Is(err, ErrMergePlaceholders) {
		t.Errorf("err = %v, want ErrMergePlaceholders", err)
	}
}

// Seven crews - 5 + 1 + 1 - make heats of 4 and 3: the heat of three sends
// its Top 2, so the Final has five, lane 1 empty, as the reference has it.
func TestMergeSplitSevenCrews(t *testing.T) {
	f := mergeFileOf(t, SplitHeats, 1)
	if err := f.MergeSplit(1, 2, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.MergeSplit(1, 2, nil); err != nil {
		t.Fatal(err)
	}
	a, b := f.Placed.Races[0], f.Placed.Races[1]
	if a.Boats() != 4 || b.Boats() != 3 || a.Progression != rule(3, roundFinal, false) || b.Progression != rule(2, roundFinal, false) {
		t.Errorf("heats = %d %q / %d %q", a.Boats(), a.Progression, b.Boats(), b.Progression)
	}
	var final Race
	for _, r := range f.Placed.Races {
		if r.Flight == roundFinal && r.Class == "W-1x" {
			final = r
		}
	}
	if n := placeholders(final); n != 5 || !final.Lanes[1].empty() {
		t.Errorf("final: %d places, lane 1 %+v; want 5 and lane 1 empty", n, final.Lanes[1])
	}
	checkClean(t, f)
}
