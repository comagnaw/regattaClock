package hsc

import (
	"errors"
	"reflect"
	"testing"
)

// heatsFile is one event of n boats, racing heats, built.
func heatsFile(t *testing.T, n int, petite bool) *File {
	t.Helper()
	reg := Regatta{Name: "Rounds", Date: fileTime, Events: []Event{event(1, "M-1x", n, 100)}}
	f := NewFile("999", reg, fileTime)
	f.Settings.Split, f.Settings.FirstStart, f.Settings.PetiteFinals = SplitHeats, "08:00", petite
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	f.Placed.Auto = false // a kept draft, as after a hand edit
	return f
}

// raceCalled is the race labelled flight, or fails.
func raceCalled(t *testing.T, f *File, flight string) Race {
	t.Helper()
	for _, r := range f.Placed.Races {
		if r.Flight == flight {
			return r
		}
	}
	t.Fatalf("no race %q in %v", flight, flights(f))
	return Race{}
}

func flights(f *File) []string {
	var out []string
	for _, r := range f.Placed.Races {
		out = append(out, r.Flight)
	}
	return out
}

func removeCalled(t *testing.T, f *File, flight string) {
	t.Helper()
	if err := f.RemoveRace(raceCalled(t, f, flight).Number); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyRaces(t *testing.T) {
	f := builtFile(t)
	empty := func() []int { return mustDraft(t, f).Notes.EmptyRaces }
	if got := empty(); len(got) != 0 {
		t.Fatalf("built: empty = %v, want none", got)
	}
	if err := f.Unplace(Spot{4, 3}); err != nil { // M-2x's only boat
		t.Fatal(err)
	}
	if got := empty(); !reflect.DeepEqual(got, []int{4}) {
		t.Errorf("boat moved out: empty = %v, want [4]", got)
	}
	f.Settings.Scratched = map[int]bool{201: true, 202: true}
	if got := empty(); !reflect.DeepEqual(got, []int{4}) {
		t.Errorf("one boat left to race: empty = %v, want [4]", got)
	}
	if err := f.RemoveRace(3); err == nil {
		t.Error("removed a race with a boat that would race")
	}
	f.Settings.Scratched[203] = true
	if got := empty(); !reflect.DeepEqual(got, []int{3, 4}) {
		t.Errorf("all scratched: empty = %v, want [3 4]", got)
	}
	if err := f.RemoveRace(3); err != nil {
		t.Fatalf("remove the scratched race: %v", err)
	}
	checkClean(t, f)

	// Clearing a scratch brings a boat whose race is gone back to place.
	delete(f.Settings.Scratched, 201)
	f.Unscratched(201, nil)
	f.Unscratched(201, nil) // already waiting: not twice
	var waiting []int
	for _, l := range f.Placed.Unplaced {
		waiting = append(waiting, l.EntryID)
	}
	if !reflect.DeepEqual(waiting, []int{301, 201}) { // 301 unplaced above
		t.Errorf("unplaced = %v, want [301 201]", waiting)
	}
	checkClean(t, f)
	f.Unscratched(101, nil) // on the sheet: stays
	if len(f.Placed.Unplaced) != 2 {
		t.Errorf("a placed boat was unplaced: %v", f.Placed.Unplaced)
	}
}

// A later round of placeholders only isn't empty.
func TestEmptyRacesSkipPlaceholders(t *testing.T) {
	f := heatsFile(t, 9, false)
	if got := mustDraft(t, f).Notes.EmptyRaces; len(got) != 0 {
		t.Errorf("empty = %v, want none (the Final has placeholders)", got)
	}
}

func TestRedealAddsRemovedFinal(t *testing.T) {
	f := heatsFile(t, 9, false)
	want := raceCalled(t, f, "Final")
	removeCalled(t, f, "Final")
	h1, h2 := raceCalled(t, f, "Heat 1").Number, raceCalled(t, f, "Heat 2").Number
	if got := mustDraft(t, f).Notes.MissingRounds; !reflect.DeepEqual(got, []int{h1, h2}) {
		t.Fatalf("missing = %v, want [%d %d]", got, h1, h2)
	}
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	got := raceCalled(t, f, "Final")
	if got.Lanes != want.Lanes {
		t.Errorf("Final lanes = %v, want %v", got.Lanes, want.Lanes)
	}
	if got.Number <= h2 {
		t.Errorf("Final is race %d, before heat 2 (%d)", got.Number, h2)
	}
	if m := mustDraft(t, f).Notes.MissingRounds; len(m) != 0 {
		t.Errorf("after the re-deal: missing = %v", m)
	}
	checkClean(t, f)
}

func TestRedealAddsPetiteFinal(t *testing.T) {
	f := heatsFile(t, 9, true)
	petite, grand := raceCalled(t, f, "Petite Final"), raceCalled(t, f, "Grand Final")
	removeCalled(t, f, "Petite Final")
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	p, g := raceCalled(t, f, "Petite Final"), raceCalled(t, f, "Grand Final")
	if p.Lanes != petite.Lanes || g.Lanes != grand.Lanes {
		t.Errorf("lanes changed: petite %v, grand %v", p.Lanes, g.Lanes)
	}
	if p.Number != g.Number-1 {
		t.Errorf("Petite Final is race %d, Grand Final %d: want it just before", p.Number, g.Number)
	}

	// Both gone: both back, the Petite Final first.
	removeCalled(t, f, "Petite Final")
	removeCalled(t, f, "Grand Final")
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	p, g = raceCalled(t, f, "Petite Final"), raceCalled(t, f, "Grand Final")
	if p.Lanes != petite.Lanes || g.Lanes != grand.Lanes || p.Number != g.Number-1 {
		t.Errorf("both re-added: petite %d %v, grand %d %v", p.Number, p.Lanes, g.Number, g.Lanes)
	}
	if rule := raceCalled(t, f, "Heat 1").Progression; rule != "Top 3 to Grand Final, Next 3 to Petite Final" {
		t.Errorf("heat rule = %q", rule)
	}
	checkClean(t, f)
}

func TestRedealAddsSemis(t *testing.T) {
	f := heatsFile(t, 20, false)
	s1, s2, fin := raceCalled(t, f, "Semi Final 1"), raceCalled(t, f, "Semi Final 2"), raceCalled(t, f, "Final")
	removeCalled(t, f, "Final")
	removeCalled(t, f, "Semi Final 2")
	removeCalled(t, f, "Semi Final 1")
	if got := len(mustDraft(t, f).Notes.MissingRounds); got != 4 {
		t.Errorf("missing = %d races, want the 4 heats", got)
	}
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	g1, g2, gf := raceCalled(t, f, "Semi Final 1"), raceCalled(t, f, "Semi Final 2"), raceCalled(t, f, "Final")
	if g1.Lanes != s1.Lanes || g2.Lanes != s2.Lanes || gf.Lanes != fin.Lanes {
		t.Errorf("lanes: semi 1 %v, semi 2 %v, final %v", g1.Lanes, g2.Lanes, gf.Lanes)
	}
	if g1.Progression != s1.Progression || !(g1.Number < g2.Number && g2.Number < gf.Number) {
		t.Errorf("semi rule %q; order %d %d %d", g1.Progression, g1.Number, g2.Number, gf.Number)
	}
	checkClean(t, f)
}

// Semi-finals for heats the layout doesn't give are refused, and nothing
// changes.
func TestRedealRefusesSemisByHand(t *testing.T) {
	f := heatsFile(t, 20, false)
	removeCalled(t, f, "Final")
	removeCalled(t, f, "Semi Final 2")
	removeCalled(t, f, "Semi Final 1")
	h4 := raceCalled(t, f, "Heat 4")
	if err := f.SetRaceLabel(h4.Number, h4.Class, "Heat 5", h4.Progression); err != nil {
		t.Fatal(err)
	}
	before := append([]Race(nil), f.Placed.Races...)
	if err := f.RedealEvent(1, nil); !errors.Is(err, ErrSemisByHand) {
		t.Fatalf("err = %v, want ErrSemisByHand", err)
	}
	if !reflect.DeepEqual(f.Placed.Races, before) {
		t.Error("a refused re-deal changed the races")
	}
}

// Heats made by hand from flights get the Final their rule names.
func TestRedealAddsFinalForHeatsByHand(t *testing.T) {
	f := builtFile(t) // M-1x Flight 1 and 2, races 1 and 2
	for n, fl := range map[int]string{1: "Heat 1", 2: "Heat 2"} {
		if err := f.SetRaceLabel(n, "M-1x", fl, "Top 3 to Final"); err != nil {
			t.Fatal(err)
		}
	}
	if got := mustDraft(t, f).Notes.MissingRounds; !reflect.DeepEqual(got, []int{1, 2}) {
		t.Fatalf("missing = %v, want [1 2]", got)
	}
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	fin := raceCalled(t, f, "Final")
	if fin.Class != "M-1x" || !fin.hasPlaceholder() {
		t.Errorf("Final = %+v", fin)
	}
	if m := mustDraft(t, f).Notes.MissingRounds; len(m) != 0 {
		t.Errorf("missing after = %v", m)
	}
	checkClean(t, f)
}

func TestNamedRounds(t *testing.T) {
	for rule, want := range map[string][]string{
		"":                    nil,
		"Top 3 to Final":      {"Final"},
		"Top 3 to Semi Final": {"Semi Final"},
		"Top 3 to Grand Final, Next 3 to Petite Final": {"Grand Final", "Petite Final"},
	} {
		if got := namedRounds(rule); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", rule, got, want)
		}
	}
}
