package hsc

import (
	"reflect"
	"testing"
)

func TestOrderEvents(t *testing.T) {
	evs := []Event{{ID: 1, Class: "A"}, {ID: 2, Class: "B"}, {ID: 3, Class: "C"}, {ID: 4, Class: "D"}}
	ids := func(es []Event) []int {
		var out []int
		for _, e := range es {
			out = append(out, e.ID)
		}
		return out
	}
	for name, c := range map[string]struct {
		order, want []int
	}{
		"none":            {nil, []int{1, 2, 3, 4}},
		"all":             {[]int{4, 2, 1, 3}, []int{4, 2, 1, 3}},
		"some first":      {[]int{3}, []int{3, 1, 2, 4}},
		"unknown skipped": {[]int{9, 2, 2}, []int{2, 1, 3, 4}},
	} {
		if got := ids(OrderEvents(evs, c.order)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// Build lays out first rounds, then semi-finals, then finals in the event
// order: the event moved to the top leads each block.
func TestBuildFollowsEventOrder(t *testing.T) {
	reg := Regatta{Events: []Event{event(1, "M-1x", 8, 100), event(2, "W-2x", 8, 200)}}
	d, err := Build(reg, Options{Heats: true, EventOrder: []int{2}})
	if err != nil {
		t.Fatal(err)
	}
	if got := summaries(d); !reflect.DeepEqual(got, []string{
		"1 W-2x Heat 1 [Top 3 to Final] 4",
		"2 W-2x Heat 2 [Top 3 to Final] 4",
		"3 M-1x Heat 1 [Top 3 to Final] 4",
		"4 M-1x Heat 2 [Top 3 to Final] 4",
		"5 W-2x Final 0",
		"6 M-1x Final 0",
	}) {
		t.Errorf("races = %q", got)
	}
	s := Settings{Split: SplitHeats, EventOrder: []int{2, 1}}
	if o, _ := s.Options(nil); !reflect.DeepEqual(o.EventOrder, []int{2, 1}) {
		t.Errorf("options event order = %v", o.EventOrder)
	}
}
