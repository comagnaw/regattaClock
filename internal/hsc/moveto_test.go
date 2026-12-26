package hsc

import (
	"errors"
	"reflect"
	"testing"
)

func TestRoundBase(t *testing.T) {
	for in, want := range map[string]string{
		"Heat 3": "Heat", "Semi Final 12": "Semi Final", "Final": "Final", "Petite Final": "Petite Final",
		"Flight 1": "Flight", "": "", "  Heat 2 ": "Heat", "Exhibition Race": "Exhibition Race",
	} {
		if got := RoundBase(in); got != want {
			t.Errorf("RoundBase(%q) = %q, want %q", in, got, want)
		}
	}
}

// layout is races as "class round" by race number.
func layout(races []Race) []string {
	var out []string
	for i, r := range races {
		if r.Number != i+1 {
			out = append(out, "misnumbered")
		}
		out = append(out, r.Class+" "+r.Flight)
	}
	return out
}

func dayOf(labels ...[2]string) []Race {
	var out []Race
	for i, l := range labels {
		out = append(out, Race{Number: i + 1, Class: l[0], Flight: l[1]})
	}
	return out
}

func TestRoundGroupAndMovedRaces(t *testing.T) {
	day := dayOf(
		[2]string{"M-1x", "Heat 1"}, [2]string{"M-1x", "Heat 2"},
		[2]string{"W-2x", "Heat 1"}, [2]string{"W-2x", "Heat 2"}, [2]string{"W-2x", "Heat 3"}, [2]string{"W-2x", "Heat 4"},
		[2]string{"M-2x", ""},
		[2]string{"W-2x", "Semi Final 1"}, [2]string{"W-2x", "Semi Final 2"},
		[2]string{"M-1x", "Final"}, [2]string{"W-2x", "Final"},
	)
	if got := RoundGroup(day, 5); !reflect.DeepEqual(got, []int{3, 4, 5, 6}) {
		t.Errorf("W-2x heats = %v", got)
	}
	if got := RoundGroup(day, 7); !reflect.DeepEqual(got, []int{7}) {
		t.Errorf("a race with no round = %v", got)
	}
	if got := RoundGroup(day, 8); !reflect.DeepEqual(got, []int{8, 9}) {
		t.Errorf("W-2x semis = %v", got)
	}

	// The four heats to the top of the day, in their order.
	out, first, err := MovedRaces(day, []int{3, 4, 5, 6}, 1)
	if err != nil || first != 1 {
		t.Fatal(err, first)
	}
	if got := layout(out); !reflect.DeepEqual(got[:6], []string{
		"W-2x Heat 1", "W-2x Heat 2", "W-2x Heat 3", "W-2x Heat 4", "M-1x Heat 1", "M-1x Heat 2",
	}) {
		t.Errorf("heats to the top = %v", got)
	}
	// Down: M-1x's heats after M-2x.
	out, first, err = MovedRaces(day, []int{1, 2}, 8)
	if err != nil || first != 6 {
		t.Fatal(err, first)
	}
	if got := layout(out)[:8]; !reflect.DeepEqual(got, []string{
		"W-2x Heat 1", "W-2x Heat 2", "W-2x Heat 3", "W-2x Heat 4", "M-2x ", "M-1x Heat 1", "M-1x Heat 2", "W-2x Semi Final 1",
	}) {
		t.Errorf("heats down = %v", got)
	}
	// To the end; given out of order, still moved in race order.
	out, first, _ = MovedRaces(day, []int{2, 1}, len(day)+1)
	if got := layout(out); got[len(got)-2] != "M-1x Heat 1" || got[len(got)-1] != "M-1x Heat 2" || first != len(day)-1 {
		t.Errorf("to the end = %v, first %d", got, first)
	}
	for name, c := range map[string]struct {
		move   []int
		before int
	}{
		"inside the group": {[]int{3, 4, 5}, 4},
		"no race":          {[]int{99}, 1},
		"twice":            {[]int{3, 3}, 1},
		"nothing":          {nil, 1},
		"past the end":     {[]int{1}, len(day) + 2},
	} {
		if _, _, err := MovedRaces(day, c.move, c.before); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if day[0].Class != "M-1x" || day[0].Number != 1 {
		t.Error("MovedRaces changed its input")
	}
}

func TestOutOfOrder(t *testing.T) {
	ok := dayOf([2]string{"W-2x", "Heat 1"}, [2]string{"W-2x", "Heat 2"}, [2]string{"W-2x", "Semi Final 1"}, [2]string{"W-2x", "Final"})
	if a, b := OutOfOrder(ok, "W-2x"); a != "" || b != "" {
		t.Errorf("in order reported %q before %q", a, b)
	}
	bad := dayOf([2]string{"W-2x", "Heat 1"}, [2]string{"W-2x", "Semi Final 1"}, [2]string{"W-2x", "Heat 2"}, [2]string{"W-2x", "Final"})
	if a, b := OutOfOrder(bad, "W-2x"); a != "Semi Final 1" || b != "Heat 2" {
		t.Errorf("out of order = %q before %q", a, b)
	}
	if a, _ := OutOfOrder(bad, "M-1x"); a != "" {
		t.Error("another class reported")
	}
}

// MoveRaces on the draft file: breaks stay at their positions.
func TestMoveRacesKeepsBreaks(t *testing.T) {
	f := builtFile(t) // 1-2 M-1x flights, 3 W-1x, 4 M-2x
	f.Settings.Breaks = []Gap{{After: 2, Minutes: 30}}
	first, err := f.MoveRaces([]int{3, 4}, 1)
	if err != nil || first != 1 {
		t.Fatal(err, first)
	}
	if got := layout(f.Placed.Races); !reflect.DeepEqual(got, []string{"W-1x ", "M-2x ", "M-1x Flight 1", "M-1x Flight 2"}) {
		t.Errorf("after move = %v", got)
	}
	if !reflect.DeepEqual(f.Settings.Breaks, []Gap{{After: 2, Minutes: 30}}) {
		t.Errorf("break moved: %v", f.Settings.Breaks)
	}
	checkClean(t, f)
	g := NewFile("999", fileRegatta(), fileTime)
	if _, err := g.MoveRaces([]int{1}, 2); !errors.Is(err, ErrNotBuilt) {
		t.Errorf("unbuilt: %v", err)
	}
}
