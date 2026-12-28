package hsc

import (
	"fmt"
	"reflect"
	"testing"
)

// The VASRA Rankings and Seedings tables, as printed: for each race (row),
// the ranking in lanes 1-6.
var vasraTables = map[int][][Lanes]int{
	1: {{5, 3, 1, 2, 4, 6}}, // Final without heats
	2: {
		{9, 5, 1, 4, 8, 12},
		{10, 6, 2, 3, 7, 11},
	},
	3: {
		{13, 7, 1, 6, 12, 18},
		{14, 8, 2, 5, 11, 17},
		{15, 9, 3, 4, 10, 16},
	},
	4: {
		{17, 9, 1, 8, 16, 24},
		{18, 10, 2, 7, 15, 23},
		{19, 11, 3, 6, 14, 22},
		{20, 12, 4, 5, 13, 21},
	},
}

// Dealing a full field of ranked boats fills each table exactly.
func TestSeatMatchesVASRATables(t *testing.T) {
	for races, table := range vasraTables {
		got := make([][Lanes]int, races)
		for i := 0; i < races*Lanes; i++ {
			r, lane := seat(i, races)
			got[r][lane-1] = i + 1
		}
		if !reflect.DeepEqual(got, table) {
			t.Errorf("%d races:\n got %v\nwant %v", races, got, table)
		}
	}
}

// rankedEvent is an event of n boats, ids 1..n, with the first ranked of
// them ranked by id.
func rankedEvent(n, ranked int) (Regatta, map[int]int) {
	ev := Event{ID: 1, Class: "M-1x"}
	ranks := map[int]int{}
	for i := 1; i <= n; i++ {
		ev.Entries = append(ev.Entries, Entry{ID: i, EventID: 1, School: fmt.Sprintf("School %d", i)})
		if i <= ranked {
			ranks[i] = i
		}
	}
	return Regatta{Events: []Event{ev}}, ranks
}

// Seven boats in heats, at least five ranked: heat 1 has 6th, 1st, 4th in
// lanes 2-4 and sends two; heat 2 has 5th, 2nd, 3rd, 7th in lanes 2-5 and
// sends three. The Final takes them, lane 1 empty.
func TestSevenBoatException(t *testing.T) {
	r, ranks := rankedEvent(7, 7)
	d, err := Build(r, Options{Seeds: ranks, Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	h1, h2, final := d.Races[0], d.Races[1], d.Races[2]
	if got, want := laneIDs(h1), [Lanes]int{0, 6, 1, 4, 0, 0}; got != want {
		t.Errorf("heat 1 = %v, want %v", got, want)
	}
	if got, want := laneIDs(h2), [Lanes]int{0, 5, 2, 3, 7, 0}; got != want {
		t.Errorf("heat 2 = %v, want %v", got, want)
	}
	if h1.Progression != "Top 2 to Final" || h2.Progression != "Top 3 to Final" {
		t.Errorf("rules = %q / %q", h1.Progression, h2.Progression)
	}
	var lanes []string
	for _, l := range final.Lanes[1:] {
		lanes = append(lanes, l.School+" "+l.Info)
	}
	if want := []string{" ", "2nd Heat 2", "1st Heat 1", "1st Heat 2", "2nd Heat 1", "3rd Heat 2"}; final.Flight != "Final" || !reflect.DeepEqual(lanes, want) {
		t.Errorf("final %q = %q", final.Flight, lanes)
	}
	// Seven boats never get a Petite Final: four are left, too few.
	d, _ = Build(r, Options{Seeds: ranks, Heats: true, PetiteFinals: true})
	if len(d.Races) != 3 {
		t.Errorf("races with Petite Finals on = %d, want 3", len(d.Races))
	}

	// Fewer than five ranked: no swap - the 5th (here the first unranked)
	// stays in heat 1.
	r, ranks = rankedEvent(7, 4)
	d, _ = Build(r, Options{Seeds: ranks, Heats: true})
	if got := d.Races[0].Lanes[2].EntryID; got != 5 {
		t.Errorf("heat 1 lane 2 = %d, want 5 (no swap with 4 ranked)", got)
	}
	// Flights have no exception.
	r, ranks = rankedEvent(7, 7)
	d, _ = Build(r, Options{Seeds: ranks})
	if got := d.Races[0].Lanes[2].EntryID; got != 5 {
		t.Errorf("flight 1 lane 2 = %d, want 5", got)
	}
}

// The draw orders the unranked boats after the ranked ones; the same draw
// gives the same order, a boat added or taken away leaves the others' order
// alone, and a new draw gives a new order.
func TestDraw(t *testing.T) {
	ids := []int{1, 2, 3, 4, 5, 6, 7, 8}
	ranks := map[int]int{7: 1, 3: 2}
	saved := unrankedKey
	unrankedKey = drawKey
	t.Cleanup(func() { unrankedKey = saved })

	a, ranked := seedOrder(ids, ranks, 42)
	if ranked != 2 || a[0] != 7 || a[1] != 3 {
		t.Fatalf("ranked first: %v (%d ranked)", a, ranked)
	}
	if b, _ := seedOrder(ids, ranks, 42); !reflect.DeepEqual(a, b) {
		t.Errorf("same draw, different order: %v %v", a, b)
	}
	fewer, _ := seedOrder([]int{1, 2, 3, 5, 6, 7, 8}, ranks, 42) // 4 scratched
	var without4 []int
	for _, id := range a {
		if id != 4 {
			without4 = append(without4, id)
		}
	}
	if !reflect.DeepEqual(fewer, without4) {
		t.Errorf("a scratch reshuffled the rest: %v, was %v", fewer, a)
	}
	if c, _ := seedOrder(ids, ranks, 43); reflect.DeepEqual(a[2:], c[2:]) {
		t.Errorf("a new draw gave the same order: %v", c)
	}
}
