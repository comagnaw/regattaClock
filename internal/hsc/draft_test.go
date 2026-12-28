package hsc

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// event makes an event with n entries, ids base+1 to base+n, alternating
// between two schools, strokes "S1. Rower" and so on.
func event(id int, class string, n, base int) Event {
	e := Event{ID: id, Title: class, Class: class, Sequence: id}
	for i := 1; i <= n; i++ {
		school := "Lakeside Crew"
		if i%2 == 0 {
			school = "Hillview High School"
		}
		e.Entries = append(e.Entries, Entry{
			ID: base + i, EventID: id, School: school, Stroke: fmt.Sprintf("S%d. Rower", i),
		})
	}
	return e
}

// laneIDs is a race's entry ids by lane, 0 for an empty lane.
func laneIDs(r Race) [Lanes]int {
	var ids [Lanes]int
	for lane := 1; lane <= Lanes; lane++ {
		ids[lane-1] = r.Lanes[lane].EntryID
	}
	return ids
}

func TestBuildFillsLanesFromTheMiddle(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "W-1x", 4, 100)}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Races) != 1 {
		t.Fatalf("races = %d, want 1", len(d.Races))
	}
	r := d.Races[0]
	// RC order 101, 102, 103, 104 into lanes 3, 4, 2, 5.
	if got, want := laneIDs(r), [Lanes]int{0, 103, 101, 102, 104, 0}; got != want {
		t.Errorf("lanes = %v, want %v", got, want)
	}
	if r.Number != 1 || r.Class != "W-1x" || r.Flight != "" || r.Time != "" || r.Boats() != 4 {
		t.Errorf("race = %+v", r)
	}
	if l := r.Lanes[3]; l.School != "Lakeside Crew" || l.Rower != "S1. Rower" || l.Info != "" {
		t.Errorf("lane 3 = %+v", l)
	}
}

func TestBuildSplitsALargeEventIntoFlights(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-1x", 7, 100), event(2, "W-2x", 2, 200)}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Races) != 3 {
		t.Fatalf("races = %d, want 2 flights of M-1x and 1 W-2x", len(d.Races))
	}
	f1, f2, w := d.Races[0], d.Races[1], d.Races[2]
	if f1.Flight != "Flight 1" || f2.Flight != "Flight 2" || w.Flight != "" {
		t.Errorf("flights = %q %q %q", f1.Flight, f2.Flight, w.Flight)
	}
	if f1.Boats() != 3 || f2.Boats() != 4 {
		t.Errorf("flight sizes = %d and %d, want 3 and 4 (the snake's seventh boat goes to flight 2)", f1.Boats(), f2.Boats())
	}
	if f1.Number != 1 || f2.Number != 2 || w.Number != 3 {
		t.Errorf("numbers = %d %d %d", f1.Number, f2.Number, w.Number)
	}
	// Dealt in a snake: 101, 102 take lane 3; 103, 104 lane 4 coming back
	// (103 in flight 2); 105, 106 lane 2; 107 lane 5 of flight 2.
	if got, want := laneIDs(f1), [Lanes]int{0, 105, 101, 104, 0, 0}; got != want {
		t.Errorf("flight 1 lanes = %v, want %v", got, want)
	}
	if got, want := laneIDs(f2), [Lanes]int{0, 106, 102, 103, 107, 0}; got != want {
		t.Errorf("flight 2 lanes = %v, want %v", got, want)
	}
}

func TestBuildFlightsHaveNoLaterRounds(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-1x", 13, 100)}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range d.Races {
		got = append(got, fmt.Sprintf("%s:%d:%s", r.Flight, r.Boats(), r.Progression))
	}
	if want := []string{"Flight 1:5:", "Flight 2:4:", "Flight 3:4:"}; !reflect.DeepEqual(got, want) {
		t.Errorf("flights = %v, want %v", got, want)
	}
}

// Rankings spread across heats; flights aren't ranked, so there they
// neither place nor print.
func TestBuildSpreadsRankingsAcrossHeats(t *testing.T) {
	ev := event(1, "M-1x", 8, 100)
	seeds := map[int]int{108: 1, 103: 2, 105: 3, 101: 4}
	fl, err := Build(Regatta{Events: []Event{ev}}, Options{Seeds: seeds})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := laneIDs(fl.Races[0]), [Lanes]int{0, 105, 101, 104, 108, 0}; got != want || fl.Races[0].Lanes[3].Info != "" {
		t.Errorf("flights placed by ranking: %v, info %q", got, fl.Races[0].Lanes[3].Info)
	}
	d, err := Build(Regatta{Events: []Event{ev}}, Options{Seeds: seeds, Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	f1, f2 := d.Races[0], d.Races[1]
	// Rankings 1 and 4 in flight 1, 2 and 3 in flight 2 (the snake), each
	// race's best in lane 3; the unranked follow (in id order in tests).
	if got, want := laneIDs(f1), [Lanes]int{0, 102, 108, 101, 107, 0}; got != want {
		t.Errorf("flight 1 lanes = %v, want %v", got, want)
	}
	if got, want := laneIDs(f2), [Lanes]int{0, 104, 103, 105, 106, 0}; got != want {
		t.Errorf("flight 2 lanes = %v, want %v", got, want)
	}
	if f1.Lanes[3].Info != "1" || f2.Lanes[3].Info != "2" || f1.Lanes[2].Info != "" {
		t.Errorf("seed info = %q %q %q", f1.Lanes[3].Info, f2.Lanes[3].Info, f1.Lanes[2].Info)
	}
}

func TestBuildTimes(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "W-1x", 2, 100), event(2, "M-1x", 2, 200), event(3, "W-2x", 1, 300)}}
	d, err := Build(r, Options{FirstStart: "08:55", Center: 7 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, race := range d.Races {
		got = append(got, race.Time)
	}
	if want := []string{"08:55", "09:02", "09:09"}; !reflect.DeepEqual(got, want) {
		t.Errorf("times = %v, want %v", got, want)
	}
}

func TestBuildRejectsBadTimes(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "W-1x", 1, 100)}}
	if _, err := Build(r, Options{FirstStart: "9am", Center: time.Minute}); err == nil {
		t.Error("a first start that isn't HH:MM should be an error")
	}
	if _, err := Build(r, Options{FirstStart: "09:00"}); err == nil {
		t.Error("a first start without a spacing should be an error")
	}
}

func TestBuildSchoolsAndNotes(t *testing.T) {
	list, err := schools.Parse([]byte(`{"schools":{"Lakeside":["Lakeside Crew"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ev := event(1, "W-1x", 3, 100)
	ev.Entries[2].Scratched = true // 103, Lakeside Crew
	empty := event(2, "M-8+", 1, 200)
	empty.Entries[0].Scratched = true
	r := Regatta{Events: []Event{ev, empty, event(3, "W-8+", 0, 300)}}

	d, err := Build(r, Options{Schools: list, Seeds: map[int]int{101: 1, 999: 2, 103: 3}, Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Races) != 1 || d.Races[0].Boats() != 2 {
		t.Fatalf("races = %+v, want one race of two boats", d.Races)
	}
	if got := d.Races[0].Lanes[3].School; got != "Lakeside" {
		t.Errorf("known school written as %q, want the list's name", got)
	}
	if got := d.Races[0].Lanes[4].School; got != "Hillview High School" {
		t.Errorf("unknown school written as %q, want RC's name", got)
	}
	n := d.Notes
	if !reflect.DeepEqual(n.UnknownSchools, []string{"Hillview High School"}) {
		t.Errorf("UnknownSchools = %v", n.UnknownSchools)
	}
	wantScratched := []NotedEntry{
		{EntryID: 103, Class: "W-1x", School: "Lakeside", Stroke: "S3. Rower"},
		{EntryID: 201, Class: "M-8+", School: "Lakeside", Stroke: "S1. Rower"},
	}
	if !reflect.DeepEqual(n.Scratched, wantScratched) {
		t.Errorf("Scratched = %+v", n.Scratched)
	}
	if !reflect.DeepEqual(n.EmptyEvents, []string{"M-8+", "W-8+"}) {
		t.Errorf("EmptyEvents = %v", n.EmptyEvents)
	}
	if len(n.SingleBoatRaces) != 0 {
		t.Errorf("SingleBoatRaces = %v, want none", n.SingleBoatRaces)
	}
	// 999 isn't an entry; 103 is scratched, so its seed went unused too.
	if !reflect.DeepEqual(n.UnknownSeeds, []int{103, 999}) {
		t.Errorf("UnknownSeeds = %v", n.UnknownSeeds)
	}
}

func TestBuildNotesSingleBoatRaces(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "W-1x", 1, 100), event(2, "M-1x", 3, 200), event(3, "W-2x", 1, 300)}}
	d, err := Build(r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Notes.SingleBoatRaces, []int{1, 3}) {
		t.Errorf("SingleBoatRaces = %v, want [1 3]", d.Notes.SingleBoatRaces)
	}
}

func TestBuildEmptyRegatta(t *testing.T) {
	d, err := Build(Regatta{Name: "Nothing Yet"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Races) != 0 || d.Name != "Nothing Yet" {
		t.Errorf("draft = %+v", d)
	}
}

func TestBuildFromParsedRegatta(t *testing.T) {
	r, err := ParseRegatta(json.RawMessage(testBulk), json.RawMessage(testEntries10), json.RawMessage(testEntries20))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Build(r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Races) != 2 || d.Races[0].Class != "W-Jr-1x" || d.Races[1].Class != "M-Jr-2x" {
		t.Fatalf("races = %+v", d.Races)
	}
	if !reflect.DeepEqual(d.Notes.EmptyEvents, []string{"W-2-8+"}) || len(d.Notes.Scratched) != 1 {
		t.Errorf("notes = %+v", d.Notes)
	}
}
