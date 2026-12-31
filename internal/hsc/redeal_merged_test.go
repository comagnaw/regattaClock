package hsc

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

// mergedFile is W-1x (w crews) with M-1x (1 crew) merged into its race,
// built with flights and kept (a hand edit), so write-ins wait in
// Unplaced. A single X-1 race follows.
func mergedFile(t *testing.T, w int) *File {
	t.Helper()
	reg := Regatta{Name: "Merged", Date: fileTime, Events: []Event{
		event(1, "W-1x", w, 100), event(2, "M-1x", 1, 200), event(3, "X-1", 1, 300),
	}}
	f := NewFile("999", reg, fileTime)
	f.Settings.Split, f.Settings.FirstStart = SplitFlights, "08:00"
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	if err := f.MergeRaces(1, 2); err != nil {
		t.Fatal(err)
	}
	f.Placed.Auto, f.Placed.Edited = false, true
	return f
}

// laneMap is a race's crews by lane.
func laneMap(r Race) map[int]int {
	out := map[int]int{}
	for l := 1; l <= Lanes; l++ {
		if id := r.Lanes[l].EntryID; id != 0 {
			out[l] = id
		}
	}
	return out
}

// A write-in for the merged-in event: Re-deal Event deals it into the
// free outer lane; the race's own crews don't move.
func TestRedealMergedInEvent(t *testing.T) {
	f := mergedFile(t, 4) // race 1: W-1x 4 + M-1x 1, one lane free
	before := laneMap(f.Placed.Races[0])
	id, err := f.AddWriteIn(2, "Write-in Crew", "W. Rower", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RedealEvent(2, nil); err != nil {
		t.Fatal(err)
	}
	after := laneMap(f.Placed.Races[0])
	for l, e := range before {
		if e < 200 && after[l] != e {
			t.Errorf("W-1x crew %d moved from lane %d", e, l)
		}
	}
	var mLanes []int
	for l, e := range after {
		if e == 201 || e == id {
			mLanes = append(mLanes, l)
		}
	}
	slices.Sort(mLanes)
	if len(mLanes) != 2 || slices.Contains(mLanes, 3) || slices.Contains(mLanes, 4) {
		t.Errorf("M-1x lanes = %v, want two outer lanes", mLanes)
	}
	if len(f.Placed.Unplaced) != 0 {
		t.Errorf("unplaced = %+v, want the write-in placed", f.Placed.Unplaced)
	}
	checkClean(t, f)
}

// A write-in for the race's own event: its crews are dealt again, centre
// first, over the lanes the merged-in crew leaves.
func TestRedealMergedHomeEvent(t *testing.T) {
	f := mergedFile(t, 4)
	mLane := 0
	for l, e := range laneMap(f.Placed.Races[0]) {
		if e == 201 {
			mLane = l
		}
	}
	if _, err := f.AddWriteIn(1, "Write-in Crew", "W. Rower", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	r := f.Placed.Races[0]
	if r.Lanes[mLane].EntryID != 201 || r.Boats() != 6 || len(f.Placed.Unplaced) != 0 {
		t.Errorf("race = %v (M-1x was in lane %d), unplaced %d", laneMap(r), mLane, len(f.Placed.Unplaced))
	}
	checkClean(t, f)
}

// A full merged race and a write-in: the race splits in two, as Merge Into
// splits crews that don't fit - 7 crews make Flight 1 and Flight 2.
func TestRedealMergedSplitsWhenFull(t *testing.T) {
	f := mergedFile(t, 5) // race 1 full: W-1x 5 + M-1x 1
	if _, err := f.AddWriteIn(1, "Write-in Crew", "W. Rower", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range f.Placed.Races {
		got = append(got, fmt.Sprintf("%s %s %d", r.Class, r.Flight, r.Boats()))
	}
	if want := []string{"W-1x Flight 1 4", "W-1x Flight 2 3", "X-1  1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("races = %q, want %q", got, want)
	}
	if len(f.Placed.Unplaced) != 0 {
		t.Errorf("unplaced = %+v", f.Placed.Unplaced)
	}
	checkClean(t, f)
}

// An event racing in more than one race, all full, is refused.
func TestRedealMergedNoRoom(t *testing.T) {
	f := mergedFile(t, 5)
	if err := f.MergeRaces(2, 1); err == nil {
		t.Fatal("expected the full race not to merge") // stays two races
	}
	// Fill race 2 (X-1) and put a W-1x crew in it, so W-1x races in two
	// full races.
	x := &f.Placed.Races[1]
	for l := 1; l <= Lanes; l++ {
		if x.Lanes[l].empty() {
			x.Lanes[l] = Lane{EntryID: 900 + l, School: "Filler"}
		}
	}
	w := f.Placed.Races[0].Lanes[3]
	x.Lanes[3], f.Placed.Races[0].Lanes[3] = w, x.Lanes[3]
	if _, err := f.AddWriteIn(1, "Write-in Crew", "W. Rower", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := f.RedealEvent(1, nil); !errors.Is(err, ErrRedealNoRoom) {
		t.Errorf("err = %v, want ErrRedealNoRoom", err)
	}
}
