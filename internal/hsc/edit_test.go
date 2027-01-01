package hsc

import (
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/comagnaw/regattaClock/internal/reader"
)

// builtFile is fileRegatta built with flights:
//
//	race 1  M-1x Flight 1  lanes 3,4,2,5 = 101,104,105,108
//	race 2  M-1x Flight 2  lanes 3,4,2,5 = 102,103,106,107
//	race 3  W-1x           lanes 3,4,2   = 201,202,203
//	race 4  M-2x           lane  3       = 301
func builtFile(t *testing.T) *File {
	t.Helper()
	f := NewFile("999", fileRegatta(), fileTime)
	f.Settings.Split = SplitFlights
	f.Settings.FirstStart = "08:00"
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	return f
}

func entryAt(f *File, race, lane int) int { return f.Placed.Races[race-1].Lanes[lane].EntryID }

func checkClean(t *testing.T, f *File) {
	t.Helper()
	if twice, missing := f.Check(); len(twice) != 0 || len(missing) != 0 {
		t.Errorf("check: twice %v, missing %v", twice, missing)
	}
}

func TestEditsNeedABuiltDraft(t *testing.T) {
	f := NewFile("999", fileRegatta(), fileTime)
	for name, err := range map[string]error{
		"move":      f.MoveBoat(Spot{1, 3}, Spot{1, 1}),
		"unplace":   f.Unplace(Spot{1, 3}),
		"place":     f.Place(0, Spot{1, 1}),
		"redeal":    f.RedealEvent(1, nil),
		"label":     f.SetRaceLabel(1, "a", "b", "c"),
		"remove":    f.RemoveRace(1),
		"move race": f.MoveRace(1, 2),
		"merge":     f.MergeRaces(1, 2),
	} {
		if !errors.Is(err, ErrNotBuilt) {
			t.Errorf("%s: err = %v, want ErrNotBuilt", name, err)
		}
	}
	if _, err := f.AddRace(0, "a", ""); !errors.Is(err, ErrNotBuilt) {
		t.Errorf("add race: %v", err)
	}
	if twice, missing := f.Check(); twice != nil || missing != nil {
		t.Error("check on an unbuilt draft")
	}
}

func TestMoveAndSwapBoats(t *testing.T) {
	f := builtFile(t)
	if got := []int{entryAt(f, 1, 3), entryAt(f, 3, 2), entryAt(f, 4, 3)}; !reflect.DeepEqual(got, []int{101, 203, 301}) {
		t.Fatalf("layout = %v; builtFile's comment is out of date", got)
	}
	// Into an empty lane.
	if err := f.MoveBoat(Spot{1, 3}, Spot{1, 1}); err != nil {
		t.Fatal(err)
	}
	if entryAt(f, 1, 1) != 101 || !f.Placed.Races[0].Lanes[3].empty() {
		t.Errorf("move: lane 1 = %d, lane 3 = %+v", entryAt(f, 1, 1), f.Placed.Races[0].Lanes[3])
	}
	// Onto a boat: they swap, across races.
	if err := f.MoveBoat(Spot{1, 1}, Spot{3, 3}); err != nil {
		t.Fatal(err)
	}
	if entryAt(f, 1, 1) != 201 || entryAt(f, 3, 3) != 101 {
		t.Errorf("swap: %d, %d", entryAt(f, 1, 1), entryAt(f, 3, 3))
	}
	checkClean(t, f)
	for _, bad := range [][2]Spot{{{1, 3}, {1, 1}}, {{9, 1}, {1, 1}}, {{1, 1}, {1, 7}}, {{1, 1}, {0, 1}}} {
		if err := f.MoveBoat(bad[0], bad[1]); err == nil {
			t.Errorf("move %v -> %v allowed", bad[0], bad[1])
		}
	}
}

func TestUnplaceAndPlace(t *testing.T) {
	f := builtFile(t)
	if err := f.Unplace(Spot{4, 3}); err != nil {
		t.Fatal(err)
	}
	if len(f.Placed.Unplaced) != 1 || f.Placed.Unplaced[0].EntryID != 301 || f.Placed.Races[3].Boats() != 0 {
		t.Fatalf("unplaced = %+v", f.Placed.Unplaced)
	}
	d, err := f.Draft(nil)
	if err != nil || len(d.Unplaced) != 1 {
		t.Errorf("draft unplaced = %+v, %v", d.Unplaced, err)
	}
	checkClean(t, f)
	if err := f.Place(0, Spot{3, 3}); err == nil {
		t.Error("placed onto a boat")
	}
	if err := f.Place(5, Spot{3, 6}); err == nil {
		t.Error("placed a boat that isn't unplaced")
	}
	if err := f.Place(0, Spot{3, 6}); err != nil {
		t.Fatal(err)
	}
	if entryAt(f, 3, 6) != 301 || len(f.Placed.Unplaced) != 0 {
		t.Errorf("placed: lane 6 = %d, unplaced %d", entryAt(f, 3, 6), len(f.Placed.Unplaced))
	}
	if err := f.Unplace(Spot{4, 3}); err == nil {
		t.Error("unplaced an empty lane")
	}
	checkClean(t, f)
}

// A placeholder can be cleared but isn't kept as an unplaced boat.
func TestUnplacePlaceholder(t *testing.T) {
	f := NewFile("999", Regatta{Events: []Event{event(1, "M-8+", 8, 100)}}, fileTime)
	f.Settings.Split = SplitHeats
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	final := len(f.Placed.Races)
	if err := f.Unplace(Spot{final, 3}); err != nil {
		t.Fatal(err)
	}
	if len(f.Placed.Unplaced) != 0 || !f.Placed.Races[final-1].Lanes[3].empty() {
		t.Errorf("placeholder kept: %+v", f.Placed.Unplaced)
	}
}

// Exhibition and scratched are marks on the entry: printed in the words the
// app's reader takes as EXH and a scratch, they follow the boat when it
// moves and apply before and after the draft is built. A scratched boat
// isn't counted; an exhibition boat is.
func TestExhibitionAndScratched(t *testing.T) {
	f := NewFile("999", fileRegatta(), fileTime)
	f.Settings.Split = SplitHeats // rankings print with heats, not flights
	f.Settings.Seeds[101] = 1
	f.Settings.Exhibition = map[int]bool{101: true, 104: true}
	f.Settings.Scratched = map[int]bool{105: true}
	check := func(when string) {
		t.Helper()
		d := mustDraft(t, f)
		var got []string
		for _, id := range []int{101, 104, 105} {
			s := spotOf(t, d, id)
			got = append(got, d.Races[s.Race-1].Lanes[s.Lane].InfoText())
		}
		if !reflect.DeepEqual(got, []string{"EXH", "EXH", "SCR"}) { // no ranking beside EXH
			t.Errorf("%s: info rows = %q", when, got)
		}
		if n := d.Races[0].Boats() + d.Races[1].Boats(); n != 7 {
			t.Errorf("%s: boats = %d, want 7 (the scratched boat not counted)", when, n)
		}
	}
	check("live")
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	check("built")

	d := mustDraft(t, f)
	s101, s104, s105 := spotOf(t, d, 101), spotOf(t, d, 104), spotOf(t, d, 105)
	read := writeAndRead(t, d)
	at := func(s Spot) reader.RaceEntry { return read.Races[s.Race-1].Lanes[s.Lane] }
	if at(s101).Status != reader.StatusExhibition || at(s104).Status != reader.StatusExhibition || at(s105).Status != reader.StatusScratched {
		t.Errorf("read back statuses: 101=%q 104=%q 105=%q", at(s101).Status, at(s104).Status, at(s105).Status)
	}
	if e := at(s101); e.Seed != nil {
		t.Errorf("a ranking printed beside EXH: %v", *e.Seed)
	}
	// The codes are status, not info: the Info viewers see leaves them out.
	for id, s := range map[int]Spot{101: s101, 104: s104, 105: s105} {
		if q := reader.EntryQualifier("M-1x", at(s)); q != "S"+strconv.Itoa(id-100)+". Rower" {
			t.Errorf("%d info shown as %q", id, q)
		}
	}

	// The marks follow the boat; clearing one stops it printing.
	if err := f.MoveBoat(s104, Spot{3, 6}); err != nil {
		t.Fatal(err)
	}
	f.Settings.Exhibition[101] = false
	d = mustDraft(t, f)
	// It now races in W-2x's race, so it also prints its own class.
	if got := d.Races[2].Lanes[6].InfoText(); got != "M-1x EXH" {
		t.Errorf("moved boat's info row = %q", got)
	}
	if got := d.Races[s101.Race-1].Lanes[s101.Lane].InfoText(); got != "1" {
		t.Errorf("cleared exhibition still printed: %q", got)
	}
}

// In heats an exhibition boat is seeded after every other, even a ranked
// one after the unranked: it races for practice and takes no place.
func TestExhibitionSeededLast(t *testing.T) {
	f := NewFile("999", fileRegatta(), fileTime)
	f.Settings.Split = SplitHeats
	f.Settings.Seeds[101], f.Settings.Seeds[102] = 1, 2
	f.Settings.Exhibition = map[int]bool{101: true}
	d := mustDraft(t, f)
	if s := spotOf(t, d, 102); s != (Spot{1, 3}) {
		t.Errorf("the best racing boat is at %v, want race 1 lane 3", s)
	}
	// Eight boats in two heats: the last of the deal is race 1 lane 5.
	if s := spotOf(t, d, 101); s != (Spot{1, 5}) {
		t.Errorf("ranked exhibition boat at %v, want the last seat, race 1 lane 5", s)
	}

	// Flights are drawn: an exhibition boat isn't moved to the back.
	f.Settings.Split = SplitFlights
	f.Settings.Exhibition = map[int]bool{102: true}
	if s := spotOf(t, mustDraft(t, f), 102); s == (Spot{1, 5}) {
		t.Errorf("flights seeded the exhibition boat last: %v", s)
	}
}

// spotOf is where entry id races in the draft.
func spotOf(t *testing.T, d Draft, id int) Spot {
	t.Helper()
	for _, r := range d.Races {
		for ln := 1; ln <= Lanes; ln++ {
			if r.Lanes[ln].EntryID == id {
				return Spot{r.Number, ln}
			}
		}
	}
	t.Fatalf("entry %d isn't in the draft", id)
	return Spot{}
}

// Re-dealing an event places its boats again from the current seeds, in
// its own races only, keeping their marks; a merged race refuses it.
func TestRedealEvent(t *testing.T) {
	f := builtFile(t)
	f.Settings.Split = SplitHeats // rankings place with heats, not flights
	f.Settings.Seeds[108] = 1
	f.Settings.Seeds[107] = 2
	f.Settings.Exhibition = map[int]bool{104: true}
	if err := f.RedealEvent(1, nil); err != nil {
		t.Fatal(err)
	}
	want := map[Spot]int{
		{1, 3}: 108, {2, 3}: 107, // rankings 1 and 2, one per race
		// then the rest in a snake: back from race 2, out again from race 1,
		// with exhibition 104 seeded last of all
		{2, 4}: 101, {1, 4}: 102, {1, 2}: 103, {2, 2}: 105, {2, 5}: 106, {1, 5}: 104,
	}
	for s, id := range want {
		if got := entryAt(f, s.Race, s.Lane); got != id {
			t.Errorf("race %d lane %d = %d, want %d", s.Race, s.Lane, got, id)
		}
	}
	if l := mustDraft(t, f).Races[0].Lanes[5]; l.EntryID != 104 || !l.Exhibition {
		t.Errorf("exhibition mark lost in the re-deal: %+v", l)
	}
	if entryAt(f, 3, 3) != 201 || f.Placed.Races[0].Flight != "Flight 1" {
		t.Error("the re-deal touched another event or a race label")
	}
	checkClean(t, f)

	if err := f.MergeRaces(3, 4); err != nil {
		t.Fatal(err)
	}
	// A merged-in event re-deals in the race it was merged into: the
	// race's own crews stay put, it keeps to an outer lane.
	w := [3]int{entryAt(f, 3, 3), entryAt(f, 3, 4), entryAt(f, 3, 2)}
	if err := f.RedealEvent(3, nil); err != nil {
		t.Errorf("re-deal in a merged race: %v", err)
	}
	if got := [3]int{entryAt(f, 3, 3), entryAt(f, 3, 4), entryAt(f, 3, 2)}; got != w || entryAt(f, 3, 5) != 301 {
		t.Errorf("merged race after the re-deal = %v, M-2x in lane 5? %v", got, entryAt(f, 3, 5) == 301)
	}
	if err := f.RedealEvent(42, nil); err == nil {
		t.Error("re-dealt an event the regatta doesn't have")
	}
}

// Adding and removing races keeps breaks and center changes between the
// same races; moving a race leaves them where they are.
func TestRaceOrderEdits(t *testing.T) {
	f := builtFile(t)
	f.Settings.Breaks = []Gap{{After: 1, Minutes: 30}, {After: 3, Minutes: 15}}
	f.Settings.Centers = []Gap{{After: 2, Minutes: 9}}

	n, err := f.AddRace(2, "W-2x", "")
	if err != nil || n != 3 {
		t.Fatalf("add = %d, %v", n, err)
	}
	if len(f.Placed.Races) != 5 || f.Placed.Races[2].Class != "W-2x" || f.Placed.Races[4].Number != 5 || entryAt(f, 4, 3) != 201 {
		t.Errorf("after add: %d races, race 3 %q", len(f.Placed.Races), f.Placed.Races[2].Class)
	}
	if !reflect.DeepEqual(f.Settings.Breaks, []Gap{{1, 30}, {4, 15}}) || !reflect.DeepEqual(f.Settings.Centers, []Gap{{2, 9}}) {
		t.Errorf("gaps after add: breaks %v centers %v", f.Settings.Breaks, f.Settings.Centers)
	}

	if err := f.RemoveRace(4); err == nil {
		t.Error("removed a race with boats")
	}
	if err := f.RemoveRace(3); err != nil {
		t.Fatal(err)
	}
	if len(f.Placed.Races) != 4 || !reflect.DeepEqual(f.Settings.Breaks, []Gap{{1, 30}, {3, 15}}) {
		t.Errorf("after remove: %d races, breaks %v", len(f.Placed.Races), f.Settings.Breaks)
	}

	if err := f.MoveRace(4, 1); err != nil {
		t.Fatal(err)
	}
	if entryAt(f, 1, 3) != 301 || entryAt(f, 2, 3) != 101 || f.Placed.Races[0].Number != 1 {
		t.Errorf("after move: race 1 lane 3 = %d", entryAt(f, 1, 3))
	}
	if !reflect.DeepEqual(f.Settings.Breaks, []Gap{{1, 30}, {3, 15}}) {
		t.Errorf("a move shifted breaks: %v", f.Settings.Breaks)
	}
	if err := f.MoveRace(1, 9); err == nil {
		t.Error("moved a race past the end")
	}
	if err := f.SetRaceLabel(1, " M-2x ", " Final ", ""); err != nil || f.Placed.Races[0].Flight != "Final" {
		t.Errorf("label = %+v, %v", f.Placed.Races[0], err)
	}
	checkClean(t, f)

	// Removing the first race drops a break after it.
	f.Settings.Breaks = []Gap{{After: 1, Minutes: 5}}
	if err := f.Unplace(Spot{1, 3}); err != nil {
		t.Fatal(err)
	}
	if err := f.RemoveRace(1); err != nil {
		t.Fatal(err)
	}
	if len(f.Settings.Breaks) != 0 {
		t.Errorf("break after a removed first race kept: %v", f.Settings.Breaks)
	}
}

func TestMergeRaces(t *testing.T) {
	f := builtFile(t)
	f.Settings.Breaks = []Gap{{After: 4, Minutes: 10}}
	if err := f.MergeRaces(3, 4); err != nil {
		t.Fatal(err)
	}
	r := f.Placed.Races[2]
	if len(f.Placed.Races) != 3 || r.Class != "W-1x" || r.Boats() != 4 || r.Lanes[5].EntryID != 301 {
		t.Errorf("merged race = %+v; it keeps its class", r)
	}
	// The merged-in boat prints its own class; the race's own boats don't.
	d := mustDraft(t, f)
	if got := []string{d.Races[2].Lanes[5].InfoText(), d.Races[2].Lanes[3].InfoText()}; !reflect.DeepEqual(got, []string{"M-2x", ""}) {
		t.Errorf("info rows = %q, want the merged-in boat's class only", got)
	}
	f.Settings.Split = SplitHeats // rankings print with heats
	f.Settings.Seeds[301] = 2
	if got := mustDraft(t, f).Races[2].Lanes[5].InfoText(); got != "2 M-2x" {
		t.Errorf("seeded merged boat = %q", got)
	}
	got := writeAndRead(t, mustDraft(t, f)).Races[2].Lanes[5]
	if got.EntryEvent != "M-2x" || got.Seed == nil || *got.Seed != 2 {
		t.Errorf("read back: event %q seed %v", got.EntryEvent, got.Seed)
	}
	// An exhibition boat prints no ranking, only its class and EXH.
	f.Settings.Exhibition = map[int]bool{301: true}
	if got := mustDraft(t, f).Races[2].Lanes[5].InfoText(); got != "M-2x EXH" {
		t.Errorf("seeded exhibition merged boat = %q", got)
	}
	got = writeAndRead(t, mustDraft(t, f)).Races[2].Lanes[5]
	if got.EntryEvent != "M-2x" || got.Seed != nil || got.Status != reader.StatusExhibition {
		t.Errorf("read back: event %q seed %v status %q", got.EntryEvent, got.Seed, got.Status)
	}
	if !reflect.DeepEqual(f.Settings.Breaks, []Gap{{3, 10}}) {
		t.Errorf("break after the merged-away race = %v", f.Settings.Breaks)
	}
	if err := f.MergeRaces(1, 2); err == nil {
		t.Error("merged 4 boats into a race with 2 free lanes")
	}
	if err := f.MergeRaces(1, 1); err == nil {
		t.Error("merged a race with itself")
	}
	checkClean(t, f)
}

// Check finds what no edit can cause: a boat twice, or a racing entry gone.
func TestCheck(t *testing.T) {
	f := builtFile(t)
	checkClean(t, f)
	f.Placed.Races[3].Lanes[1] = f.Placed.Races[0].Lanes[3] // 101 twice
	f.Placed.Races[2].Lanes[2] = Lane{}                     // 203 gone
	twice, missing := f.Check()
	if !reflect.DeepEqual(twice, []int{101}) || !reflect.DeepEqual(missing, []int{203}) {
		t.Errorf("check = twice %v, missing %v", twice, missing)
	}
}

// Edits survive a save and reopen.
func TestEditsSaved(t *testing.T) {
	f := builtFile(t)
	f.Settings.Exhibition = map[int]bool{101: true}
	_ = f.Unplace(Spot{4, 3})
	_ = f.MergeRaces(1, 2)
	path := filepath.Join(t.TempDir(), "d.hsc.json")
	if err := f.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Placed, f.Placed) || !got.Settings.Exhibition[101] {
		t.Errorf("placement or marks differ after reopening")
	}
}
