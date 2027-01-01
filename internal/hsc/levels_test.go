package hsc

import (
	"path/filepath"
	"reflect"
	"testing"
)

// An event's level is its class's middle; one with none is level 1.
func TestLevel(t *testing.T) {
	for class, want := range map[string]string{
		"W-1x": "1", "M-2x": "1", "W-1-4x": "1", "M-2-8+": "2", "M-Jr-8+": "Jr",
		"W-N-4+": "N", "W-Fr-4x": "Fr", "W-1x & W-N-1x": "1", "W-N-1x & W-1x": "N", "Exhibition": "1",
	} {
		if got := Level(class); got != want {
			t.Errorf("Level(%q) = %q, want %q", class, got, want)
		}
	}
	r := Regatta{Events: []Event{
		event(1, "W-N-4+", 1, 100), event(2, "W-Jr-1x", 1, 200), event(3, "W-3-8+", 1, 300),
		event(4, "W-1x", 1, 400), event(5, "M-10-8+", 1, 500), event(6, "W-2-4x", 1, 600), event(7, "M-Fr-4x", 1, 700),
	}}
	if got := Levels(r); !reflect.DeepEqual(got, []string{"1", "2", "3", "10", "Fr", "Jr", "N"}) {
		t.Errorf("Levels = %q", got)
	}
}

// Heats for every event, none, or by the ticked levels - 1, 2 and Jr until
// the HSC ticks others; an empty list ticks none.
func TestHeatsFor(t *testing.T) {
	heats := Settings{Split: SplitHeats}
	flights := Settings{Split: SplitFlights}
	byLevel := Settings{Split: SplitByLevel}
	for class, want := range map[string]bool{"W-1x": true, "W-2-4x": true, "M-Jr-8+": true, "W-3-8+": false, "W-N-4+": false, "M-Fr-4x": false} {
		if got := byLevel.HeatsFor(class); got != want {
			t.Errorf("default levels, %s: heats %v", class, got)
		}
		if !heats.HeatsFor(class) || flights.HeatsFor(class) {
			t.Errorf("%s: heats/flights don't decide for every event", class)
		}
	}
	byLevel.HeatLevels = []string{}
	if byLevel.HeatsFor("W-1x") || !byLevel.AnyHeats() {
		t.Error("no level ticked: an event still races heats")
	}
	byLevel.HeatLevels = []string{"n"}
	if !byLevel.HeatsFor("W-N-4+") || byLevel.HeatsFor("W-1x") {
		t.Error("levels are matched without case, and only those ticked")
	}
	if (Settings{}).AnyHeats() || flights.AnyHeats() {
		t.Error("AnyHeats without heats")
	}
}

// A regatta with heats for upper levels and flights for the rest: each
// event races its level's way. A flight event ignores its rankings - they
// neither place nor print, nor are they reported as unknown.
func TestBuildHeatsByLevel(t *testing.T) {
	r := Regatta{Events: []Event{
		event(1, "W-1x", 8, 100),    // level 1: heats, Petite and Grand Final
		event(2, "W-N-1x", 8, 200),  // level N: two flights
		event(3, "W-Jr-2x", 3, 300), // level Jr, one race: a straight Final
		event(4, "W-3-8+", 3, 400),  // level 3, one race: no round
	}}
	s := Settings{Split: SplitByLevel, PetiteFinals: true, Seeds: map[int]int{101: 1, 208: 1}}
	o, err := s.Options(nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Build(r, o)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"1 W-1x Heat 1 [Top 3 to Grand Final, Next 3 to Petite Final] 4",
		"2 W-1x Heat 2 [Top 3 to Grand Final, Next 3 to Petite Final] 4",
		"3 W-N-1x Flight 1 4",
		"4 W-N-1x Flight 2 4",
		"5 W-Jr-2x Final 3",
		"6 W-3-8+  3",
		"7 W-1x Petite Final 0",
		"8 W-1x Grand Final 0",
	}
	if got := summaries(d); !reflect.DeepEqual(got, want) {
		t.Errorf("races =\n%q\nwant\n%q", got, want)
	}
	if l := d.Races[0].Lanes[3]; l.EntryID != 101 || l.Info != "1" {
		t.Errorf("heat event's ranked boat = %+v, want 101 in lane 3 printing 1", l)
	}
	for _, r := range d.Races[2:4] {
		for _, l := range r.Lanes[1:] {
			if l.EntryID == 208 && l.Info != "" {
				t.Errorf("a flight event printed a ranking: %+v", l)
			}
		}
	}
	if len(d.Notes.UnknownSeeds) != 0 {
		t.Errorf("a flight event's ranking reported unknown: %v", d.Notes.UnknownSeeds)
	}

	// No level ticked: every event races flights, Petite Finals or not.
	s.HeatLevels = []string{}
	o, _ = s.Options(nil)
	d, err = Build(r, o)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Races {
		if r.Progression != "" || r.Flight != "" && r.Flight[:6] != "Flight" {
			t.Errorf("no levels ticked, yet %s %s", r.Class, r.Flight)
		}
	}
}

// The file keeps the ticked levels: none ticked stays none, not the
// defaults.
func TestHeatLevelsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.hsc.json")
	for _, levels := range [][]string{nil, {}, {"1", "N"}} {
		f := NewFile("999", fileRegatta(), fileTime)
		f.Settings.Split, f.Settings.HeatLevels = SplitByLevel, levels
		if err := f.SaveFile(path); err != nil {
			t.Fatal(err)
		}
		g, err := LoadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if (g.Settings.HeatLevels == nil) != (levels == nil) || !reflect.DeepEqual(g.Settings.HeatLevelsInForce(), f.Settings.HeatLevelsInForce()) {
			t.Errorf("saved %q, loaded %q", levels, g.Settings.HeatLevels)
		}
	}
}

// Re-deal follows the event's own mode: a flight event's rankings don't
// place its boats, a heat event's do.
func TestRedealByLevel(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "W-1x", 8, 100), event(2, "W-N-1x", 8, 200)}}
	f := NewFile("999", r, fileTime)
	f.Settings.Split = SplitByLevel
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	f.Settings.Seeds[108] = 1
	f.Settings.Seeds[208] = 1
	for ev, id := range map[int]int{1: 108, 2: 208} {
		if err := f.RedealEvent(ev, nil); err != nil {
			t.Fatal(err)
		}
		at := Spot{}
		for i, race := range f.Placed.Races {
			for ln := 1; ln <= Lanes; ln++ {
				if race.Lanes[ln].EntryID == id {
					at = Spot{i + 1, ln}
				}
			}
		}
		if ranked := at.Lane == 3 && at.Race == 1; ranked != (ev == 1) {
			t.Errorf("event %d: ranked boat %d at %v", ev, id, at)
		}
	}
}

// Merge Into's split follows the mode of the race merged into: W-1x is
// level 1, so heats when 1 is ticked and flights when it isn't.
func TestMergeSplitByLevel(t *testing.T) {
	for _, c := range []struct {
		levels []string
		heats  bool
	}{{nil, true}, {[]string{"Jr"}, false}} {
		f := mergeFile(t, SplitByLevel)
		f.Settings.HeatLevels = c.levels
		if err := f.MergeSplit(1, 2, nil); err != nil { // W-1x + M-1x: 6, fits
			t.Fatal(err)
		}
		p, err := f.PlanMerge(1, 2) // + W-2x: 8, split
		if err != nil || !p.Split || p.Heats != c.heats || p.Final != c.heats {
			t.Errorf("levels %q: plan = %+v, %v; want heats %v", c.levels, p, err, c.heats)
		}
	}
}
