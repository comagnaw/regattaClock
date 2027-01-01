package hsc

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// handSplit is what Build made for an event, with its later rounds emptied
// and its heats' rules cleared - as if the HSC had split the event by hand
// and added the finals as empty races.
func handSplit(t *testing.T, boats int) (built Draft, f *File) {
	t.Helper()
	d, err := Build(Regatta{Events: []Event{event(1, "W-2x", boats, 100)}}, Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	races := append([]Race(nil), d.Races...)
	for i := range races {
		if races[i].Boats() == 0 {
			races[i].Lanes = [Lanes + 1]Lane{}
		} else {
			races[i].Progression = ""
		}
	}
	return d, &File{Placed: &Placement{Races: races}}
}

// Filling the finals of a hand split gives the lanes and rules Build gives.
func TestFillFromRacesMatchesBuild(t *testing.T) {
	for _, c := range []struct {
		boats          int
		heats          []int
		petite, final_ int
	}{
		{8, []int{1, 2}, 3, 4},     // two heats
		{15, []int{1, 2, 3}, 4, 5}, // three heats
	} {
		built, f := handSplit(t, c.boats)
		// The Final first: its heats' rules don't name the Petite Final
		// until that is filled too.
		if err := f.FillFromRaces(c.final_, c.heats); err != nil {
			t.Fatal(err)
		}
		if got, want := f.Placed.Races[0].Progression, map[int]string{2: "Top 3 to Grand Final", 3: "Top 2 to Grand Final"}[len(c.heats)]; got != want {
			t.Errorf("%d boats: rule after the Final = %q", c.boats, got)
		}
		if err := f.FillFromRaces(c.petite, c.heats); err != nil {
			t.Fatal(err)
		}
		for i, want := range built.Races {
			got := f.Placed.Races[i]
			if got.Lanes != want.Lanes || got.Progression != want.Progression {
				t.Errorf("%d boats, race %d =\n%+v %q\nwant\n%+v %q", c.boats, i+1, got.Lanes, got.Progression, want.Lanes, want.Progression)
			}
		}
		// Filling again replaces the placeholders, with the same result.
		if err := f.FillFromRaces(c.final_, c.heats); err != nil || f.Placed.Races[c.final_-1].Lanes != built.Races[c.final_-1].Lanes {
			t.Errorf("%d boats: refill = %v", c.boats, err)
		}
	}
}

// Two semi-finals fill a Final, labelled as the semis are.
func TestFillFromSemiFinals(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "W-2x", 20, 100)}}, Options{Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	f := &File{Placed: &Placement{Races: append([]Race(nil), d.Races...)}}
	final := len(d.Races)
	f.Placed.Races[final-1].Lanes = [Lanes + 1]Lane{}
	if err := f.FillFromRaces(final, []int{final - 2, final - 1}); err != nil {
		t.Fatal(err)
	}
	if f.Placed.Races[final-1].Lanes != d.Races[final-1].Lanes {
		t.Errorf("final from semis = %v, want %v", sources(f.Placed.Races[final-1]), sources(d.Races[final-1]))
	}
	if got := f.Placed.Races[final-2].Progression; got != "Top 3 to Final" {
		t.Errorf("semi rule = %q", got)
	}
}

func TestFillFromRacesRefuses(t *testing.T) {
	_, f := handSplit(t, 8)                                  // heats 1-2, Petite Final 3, Final 4
	if _, err := f.AddRace(4, "W-2x", "Final"); err != nil { // race 5
		t.Fatal(err)
	}
	f.Placed.Races[2].Lanes[1] = Lane{EntryID: 101, School: "Lakeside Crew"}
	for name, c := range map[string]struct {
		target  int
		sources []int
		want    error
	}{
		"one race":     {4, []int{1}, ErrFillSources},
		"four races":   {5, []int{1, 2, 3, 4}, ErrFillSources},
		"a later race": {2, []int{1, 3}, nil},
		"itself":       {2, []int{1, 2}, nil},
		"twice":        {4, []int{1, 1}, nil},
		"no race 0":    {4, []int{0, 1}, nil},
		"no race 9":    {9, []int{1, 2}, nil},
		"over a crew":  {3, []int{1, 2}, ErrRaceHasCrews},
	} {
		err := f.FillFromRaces(c.target, c.sources)
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}
	g := NewFile("999", fileRegatta(), fileTime)
	if err := g.FillFromRaces(1, []int{1, 2}); !errors.Is(err, ErrNotBuilt) {
		t.Errorf("unbuilt: %v", err)
	}
}

func TestSetPlaceholder(t *testing.T) {
	_, f := handSplit(t, 8)
	f.Placed.Races[1].Flight = "" // labelled by number
	if err := f.SetPlaceholder(Spot{4, 2}, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err := f.SetPlaceholder(Spot{4, 3}, 2, 2); err != nil {
		t.Fatal(err)
	}
	r := f.Placed.Races[3]
	if got := sources(r)[1:3]; !reflect.DeepEqual(got, []string{"1st Heat 1", "2nd Race 2"}) {
		t.Errorf("placeholders = %v", got)
	}
	if !r.Lanes[2].Placeholder || r.Boats() != 0 {
		t.Errorf("lane 2 = %+v, boats %d", r.Lanes[2], r.Boats())
	}
	// Over a placeholder: replaced.
	if err := f.SetPlaceholder(Spot{4, 2}, 3, 1); err != nil || f.Placed.Races[3].Lanes[2].School != "3rd" {
		t.Errorf("replace: %v %+v", err, f.Placed.Races[3].Lanes[2])
	}
	for name, err := range map[string]error{
		"over a crew":  f.SetPlaceholder(Spot{2, 3}, 1, 1),
		"later race":   f.SetPlaceholder(Spot{3, 1}, 1, 4),
		"same race":    f.SetPlaceholder(Spot{3, 1}, 1, 3),
		"place 0":      f.SetPlaceholder(Spot{4, 1}, 0, 1),
		"place 7":      f.SetPlaceholder(Spot{4, 1}, 7, 1),
		"no such lane": f.SetPlaceholder(Spot{4, 7}, 1, 1),
		"no such race": f.SetPlaceholder(Spot{4, 1}, 1, 9),
	} {
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if !errors.Is(f.SetPlaceholder(Spot{2, 3}, 1, 1), ErrRaceHasCrews) {
		t.Error("over a crew: want ErrRaceHasCrews")
	}
}

// Seven boats split by hand fill their Final as Build does: the 3-boat heat
// sends Top 2, the 4-boat heat Top 3, lane 1 stays empty - whichever heat
// is which. They have no Petite Final.
func TestFillSevenBoats(t *testing.T) {
	built, f := handSplit(t, 7) // heat 1 has 3 boats, heat 2 has 4; the Final is race 3
	if err := f.FillFromRaces(3, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	for i, want := range built.Races {
		if got := f.Placed.Races[i]; got.Lanes != want.Lanes || got.Progression != want.Progression {
			t.Errorf("race %d = %+v %q, want %+v %q", i+1, got.Lanes, got.Progression, want.Lanes, want.Progression)
		}
	}
	// The heats the other way round: the 4-boat heat first.
	_, f = handSplit(t, 7)
	f.Placed.Races[0], f.Placed.Races[1] = f.Placed.Races[1], f.Placed.Races[0]
	f.Placed.Races[0].Flight, f.Placed.Races[1].Flight = "Heat 1", "Heat 2"
	if err := f.FillFromRaces(3, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if got := []string{f.Placed.Races[0].Progression, f.Placed.Races[1].Progression}; !reflect.DeepEqual(got, []string{"Top 3 to Final", "Top 2 to Final"}) {
		t.Errorf("rules = %q", got)
	}
	final := f.Placed.Races[2]
	if final.Lanes[1] != (Lane{}) || final.Lanes[3].School != "1st" || final.Lanes[3].Info != "Heat 2" || final.Lanes[6].Info != "Heat 1" {
		t.Errorf("final = %+v", final.Lanes)
	}
	if err := f.FillFromRaces(3, []int{1, 2}); err != nil { // a Petite Final race
		t.Fatal(err)
	}
	f.Placed.Races[2].Flight = "Petite Final"
	if err := f.FillFromRaces(3, []int{1, 2}); !errors.Is(err, ErrSevenNoPetite) {
		t.Errorf("petite = %v, want ErrSevenNoPetite", err)
	}
}

// A hand split into uneven heats: each heat advances one fewer than its
// boats, never more than the pattern's count, and the short heat takes the
// slot whose missing boat would sit in an outside lane.
func TestFillUnevenHeats(t *testing.T) {
	// 8 boats as 3 and 5: the 3-boat heat sends Top 2, lane 1 stays empty.
	_, f := handSplit(t, 8) // heats 1-2, Petite Final 3, Final 4
	h1, h2 := &f.Placed.Races[0], &f.Placed.Races[1]
	h2.Lanes[6], h1.Lanes[5] = h1.Lanes[5], Lane{}
	if a, b := h1.Boats(), h2.Boats(); a != 3 || b != 5 {
		t.Fatalf("heats hold %d and %d boats", a, b)
	}
	if err := f.FillFromRaces(4, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if got := []string{h1.Progression, h2.Progression}; !reflect.DeepEqual(got, []string{"Top 2 to Grand Final", "Top 3 to Grand Final"}) {
		t.Errorf("rules = %q", got)
	}
	final := f.Placed.Races[3].Lanes
	want := []string{"", "2nd Heat 2", "1st Heat 1", "1st Heat 2", "2nd Heat 1", "3rd Heat 2"}
	for i, w := range want {
		if got := strings.TrimSpace(final[i+1].School + " " + final[i+1].Info); got != w {
			t.Errorf("final lane %d = %q, want %q", i+1, got, w)
		}
	}

	// 15 boats with heat 2 down to 2: it sends Top 1 and takes the slot
	// whose 2nd place sits in lane 1.
	_, f = handSplit(t, 15) // heats 1-3, Petite Final 4, Final 5
	h2 = &f.Placed.Races[1]
	for i := 1; i <= Lanes && h2.Boats() > 2; i++ {
		if h2.Lanes[i].School != "" {
			h2.Lanes[i] = Lane{}
		}
	}
	if err := f.FillFromRaces(5, []int{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if h2.Progression != "Top 1 to Grand Final" || f.Placed.Races[0].Progression != "Top 2 to Grand Final" {
		t.Errorf("rules = %q, %q", f.Placed.Races[0].Progression, h2.Progression)
	}
	final = f.Placed.Races[4].Lanes
	want = []string{"", "2nd Heat 1", "1st Heat 3", "1st Heat 1", "1st Heat 2", "2nd Heat 3"}
	for i, w := range want {
		if got := strings.TrimSpace(final[i+1].School + " " + final[i+1].Info); got != w {
			t.Errorf("15 boats: final lane %d = %q, want %q", i+1, got, w)
		}
	}
}
