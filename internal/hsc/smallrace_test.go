package hsc

import (
	"reflect"
	"testing"
)

// Small races are first-round races of two crews up to SmallRaceMax (3 by
// default); one-boat races have their own note, and a merged race counts
// all its crews.
func TestSmallRaces(t *testing.T) {
	reg := Regatta{Name: "Small", Date: fileTime, Events: []Event{
		event(1, "M-1x", 1, 100), event(2, "W-1x", 2, 200), event(3, "M-2x", 3, 300), event(4, "W-2x", 4, 400),
	}}
	f := NewFile("999", reg, fileTime)
	f.Settings.Split, f.Settings.FirstStart = SplitFlights, "08:00"
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	small := func() []int { return mustDraft(t, f).Notes.SmallRaces }
	if got := small(); !reflect.DeepEqual(got, []int{2, 3}) {
		t.Errorf("default (3): small = %v, want [2 3]", got)
	}
	if got := mustDraft(t, f).Notes.SingleBoatRaces; !reflect.DeepEqual(got, []int{1}) {
		t.Errorf("one-boat = %v, want [1]", got)
	}
	f.Settings.SmallRace = 2
	if got := small(); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("2: small = %v, want [2]", got)
	}
	f.Settings.SmallRace = 1
	if got := small(); len(got) != 0 {
		t.Errorf("1: small = %v, want none", got)
	}
	f.Settings.SmallRace = 0
	if err := f.MergeRaces(4, 2); err != nil { // W-1x's 2 into W-2x's 4
		t.Fatal(err)
	}
	if got := small(); !reflect.DeepEqual(got, []int{2}) { // M-2x, now race 2
		t.Errorf("after the merge: small = %v, want [2]", got)
	}
}
