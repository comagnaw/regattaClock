package hsc

import (
	"reflect"
	"testing"
)

// heatsAndFinal is W-2x Heat 1 (crew 1), Heat 2 (crew 2), Heat 3 (crew 3),
// M-1x Heat 1, and a W-2x Final whose lanes name the heats.
func heatsAndFinal() *File {
	heat := func(n, crew int, class string) Race {
		r := Race{Number: n, Class: class, Flight: "Heat " + string(rune('0'+n))}
		r.Lanes[3] = Lane{EntryID: crew, School: "S"}
		return r
	}
	final := Race{Number: 5, Class: "W-2x", Flight: "Final"}
	final.Lanes[2] = Lane{School: "1st", Info: "Heat 1", Placeholder: true}
	final.Lanes[3] = Lane{School: "1st", Info: "Heat 2", Placeholder: true}
	final.Lanes[4] = Lane{School: "1st", Info: "Heat 3", Placeholder: true}
	final.Lanes[5] = Lane{School: "2nd", Info: "Heat 1", Placeholder: true}
	m := heat(4, 40, "M-1x")
	m.Flight = "Heat 1"
	return &File{Placed: &Placement{Races: []Race{heat(1, 1, "W-2x"), heat(2, 2, "W-2x"), heat(3, 3, "W-2x"), m, final}}}
}

// heatOf is the round of the race holding crew.
func heatOf(f *File, crew int) string {
	for _, r := range f.Placed.Races {
		if r.Lanes[3].EntryID == crew {
			return r.Flight
		}
	}
	return ""
}

func finalInfo(f *File) []string {
	for _, r := range f.Placed.Races {
		if r.Flight == "Final" {
			return []string{r.Lanes[2].Info, r.Lanes[3].Info, r.Lanes[4].Info, r.Lanes[5].Info}
		}
	}
	return nil
}

// Heat 1 moved after Heat 2: the first to race is Heat 1 again, and the
// Final's placeholders follow the races they named.
func TestReorderRenumbersHeats(t *testing.T) {
	f := heatsAndFinal()
	if err := f.MoveRace(1, 2); err != nil {
		t.Fatal(err)
	}
	if heatOf(f, 2) != "Heat 1" || heatOf(f, 1) != "Heat 2" || heatOf(f, 3) != "Heat 3" {
		t.Errorf("heats = crew 1 %q, crew 2 %q, crew 3 %q", heatOf(f, 1), heatOf(f, 2), heatOf(f, 3))
	}
	// Crew 1's race was Heat 1, now Heat 2: the Final's "Heat 1" lanes say
	// Heat 2, and the old Heat 2's say Heat 1.
	if got := finalInfo(f); !reflect.DeepEqual(got, []string{"Heat 2", "Heat 1", "Heat 3", "Heat 2"}) {
		t.Errorf("final placeholders = %q", got)
	}
	if got := f.Renumbered(); !reflect.DeepEqual(got, []Rename{
		{Race: 1, Class: "W-2x", From: "Heat 2", To: "Heat 1"},
		{Race: 2, Class: "W-2x", From: "Heat 1", To: "Heat 2"},
	}) {
		t.Errorf("renumbered = %+v", got)
	}
	if f.Renumbered() != nil {
		t.Error("Renumbered didn't clear")
	}
	if heatOf(f, 40) != "Heat 1" {
		t.Error("another event's heat was renumbered")
	}
}

// Move To with a group, the end of the day: in order, nothing renumbered.
func TestReorderInOrderRenumbersNothing(t *testing.T) {
	f := heatsAndFinal()
	if _, err := f.MoveRaces([]int{1, 2, 3}, 5); err != nil {
		t.Fatal(err)
	}
	if got := f.Renumbered(); got != nil {
		t.Errorf("renumbered = %+v", got)
	}
	if got := finalInfo(f); !reflect.DeepEqual(got, []string{"Heat 1", "Heat 2", "Heat 3", "Heat 1"}) {
		t.Errorf("final placeholders = %q", got)
	}
}

// A round's own numbers are handed out again: Heats 1 and 3 stay 1 and 3.
// Labels without a number, or not "<round> <number>", are left alone.
func TestRenumberKeepsTheRoundsNumbers(t *testing.T) {
	f := &File{Placed: &Placement{Races: []Race{
		{Number: 1, Class: "A", Flight: "Heat 3"},
		{Number: 2, Class: "A", Flight: "Heat 1A"},
		{Number: 3, Class: "A", Flight: "Heat 1"},
		{Number: 4, Class: "A", Flight: "Exhibition Race"},
	}}}
	if err := f.MoveRace(4, 4); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range f.Placed.Races {
		got = append(got, r.Flight)
	}
	if !reflect.DeepEqual(got, []string{"Heat 1", "Heat 1A", "Heat 3", "Exhibition Race"}) {
		t.Errorf("rounds = %q", got)
	}
}

func TestRoundNumber(t *testing.T) {
	for in, want := range map[string]struct {
		base string
		n    int
		ok   bool
	}{
		"Heat 2": {"Heat", 2, true}, "Semi Final 1": {"Semi Final", 1, true}, " Flight 10 ": {"Flight", 10, true},
		"Final": {}, "Heat 1A": {}, "": {},
	} {
		b, n, ok := roundNumber(in)
		if b != want.base || n != want.n || ok != want.ok {
			t.Errorf("roundNumber(%q) = %q %d %v", in, b, n, ok)
		}
	}
}
