package hsc

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// summary is a race as "number flight [progression] boats", for comparing a
// draft's race list at a glance.
func summary(r Race) string {
	s := fmt.Sprintf("%d %s %s", r.Number, r.Class, r.Flight)
	if r.Progression != "" {
		s += " [" + r.Progression + "]"
	}
	return fmt.Sprintf("%s %d", s, r.Boats())
}

func summaries(d Draft) []string {
	var out []string
	for _, r := range d.Races {
		out = append(out, summary(r))
	}
	return out
}

// sources is a race's lanes 1-6 as "place race": the place written in the
// school row and the race it comes from in the info row.
func sources(r Race) []string {
	var out []string
	for lane := 1; lane <= Lanes; lane++ {
		l := r.Lanes[lane]
		if !l.Placeholder {
			out = append(out, "not a placeholder: "+l.School)
			continue
		}
		out = append(out, l.School+" "+l.Info)
	}
	return out
}

func TestHeatsTwoHeatsWithPetiteFinal(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-1x", 8, 100)}}, Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"1 M-1x Heat 1 [Top 3 to Grand Final, Next 3 to Petite Final] 4",
		"2 M-1x Heat 2 [Top 3 to Grand Final, Next 3 to Petite Final] 4",
		"3 M-1x Petite Final 0",
		"4 M-1x Grand Final 0",
	}
	if got := summaries(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("races =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The reference's MiddleOutLowAlternatingReverse patterns.
	if got := sources(d.Races[3]); !reflect.DeepEqual(got, []string{
		"3rd Heat 1", "2nd Heat 2", "1st Heat 1", "1st Heat 2", "2nd Heat 1", "3rd Heat 2",
	}) {
		t.Errorf("final lanes = %v", got)
	}
	if got := sources(d.Races[2]); !reflect.DeepEqual(got, []string{
		"6th Heat 1", "5th Heat 2", "4th Heat 1", "4th Heat 2", "5th Heat 1", "6th Heat 2",
	}) {
		t.Errorf("petite final lanes = %v", got)
	}
	for _, r := range d.Races[2:] {
		for lane := 1; lane <= Lanes; lane++ {
			if l := r.Lanes[lane]; !l.Placeholder || l.EntryID != 0 || l.Rower != "" {
				t.Errorf("race %d lane %d holds a boat: %+v", r.Number, lane, l)
			}
		}
		if r.Boats() != 0 {
			t.Errorf("race %d counts %d boats, want placeholders not counted", r.Number, r.Boats())
		}
	}
	if len(d.Notes.SingleBoatRaces) != 0 {
		t.Errorf("empty later rounds counted as one-boat races: %v", d.Notes.SingleBoatRaces)
	}
}

func TestHeatsWithoutPetiteFinal(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-1x", 12, 100)}}, Options{Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"1 M-1x Heat 1 [Top 3 to Final] 6",
		"2 M-1x Heat 2 [Top 3 to Final] 6",
		"3 M-1x Final 0",
	}
	if got := summaries(d); !reflect.DeepEqual(got, want) {
		t.Errorf("races = %v, want %v", got, want)
	}
}

func TestHeatsThreeHeats(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "W-2x", 15, 100)}}, Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := summaries(d); !reflect.DeepEqual(got, []string{
		"1 W-2x Heat 1 [Top 2 to Grand Final, Next 2 to Petite Final] 5",
		"2 W-2x Heat 2 [Top 2 to Grand Final, Next 2 to Petite Final] 5",
		"3 W-2x Heat 3 [Top 2 to Grand Final, Next 2 to Petite Final] 5",
		"4 W-2x Petite Final 0",
		"5 W-2x Grand Final 0",
	}) {
		t.Errorf("races = %v", got)
	}
	// MiddleOutHigh.
	if got := sources(d.Races[4]); !reflect.DeepEqual(got, []string{
		"2nd Heat 3", "2nd Heat 1", "1st Heat 2", "1st Heat 1", "1st Heat 3", "2nd Heat 2",
	}) {
		t.Errorf("final lanes = %v", got)
	}
	if got := sources(d.Races[3]); !reflect.DeepEqual(got, []string{
		"4th Heat 3", "4th Heat 1", "3rd Heat 2", "3rd Heat 1", "3rd Heat 3", "4th Heat 2",
	}) {
		t.Errorf("petite final lanes = %v", got)
	}
}

func TestHeatsFourHeatsToSemiFinals(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-8+", 20, 100)}}, Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := summaries(d); !reflect.DeepEqual(got, []string{
		"1 M-8+ Heat 1 [Top 3 to Semi Final] 5",
		"2 M-8+ Heat 2 [Top 3 to Semi Final] 5",
		"3 M-8+ Heat 3 [Top 3 to Semi Final] 5",
		"4 M-8+ Heat 4 [Top 3 to Semi Final] 5",
		"5 M-8+ Semi Final 1 [Top 3 to Grand Final, Next 3 to Petite Final] 0",
		"6 M-8+ Semi Final 2 [Top 3 to Grand Final, Next 3 to Petite Final] 0",
		"7 M-8+ Petite Final 0",
		"8 M-8+ Grand Final 0",
	}) {
		t.Errorf("races = %v", got)
	}
	// MiddleOutLow into the semi-finals, then the two-race pattern from them.
	if got := sources(d.Races[4]); !reflect.DeepEqual(got, []string{
		"3rd Heat 1", "2nd Heat 4", "1st Heat 1", "1st Heat 4", "2nd Heat 1", "3rd Heat 4",
	}) {
		t.Errorf("semi final 1 lanes = %v", got)
	}
	if got := sources(d.Races[5]); !reflect.DeepEqual(got, []string{
		"3rd Heat 2", "2nd Heat 3", "1st Heat 2", "1st Heat 3", "2nd Heat 2", "3rd Heat 3",
	}) {
		t.Errorf("semi final 2 lanes = %v", got)
	}
	if got := sources(d.Races[7]); !reflect.DeepEqual(got, []string{
		"3rd Semi Final 1", "2nd Semi Final 2", "1st Semi Final 1", "1st Semi Final 2", "2nd Semi Final 1", "3rd Semi Final 2",
	}) {
		t.Errorf("final lanes = %v", got)
	}
}

func TestHeatsWithoutPetiteFinalFromSemiFinals(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-8+", 24, 100)}}, Options{Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	got := summaries(d)
	if got[4] != "5 M-8+ Semi Final 1 [Top 3 to Final] 0" || got[len(got)-1] != "7 M-8+ Final 0" || len(got) != 7 {
		t.Errorf("races = %v", got)
	}
}

func TestHeatsSmallEventRacesAStraightFinal(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "W-1x", 6, 100)}}, Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := summaries(d); !reflect.DeepEqual(got, []string{"1 W-1x Final 6"}) {
		t.Errorf("races = %v", got)
	}
}

func TestHeatsBeyondTheReference(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-1x", 25, 100)}}, Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Races) != 5 {
		t.Fatalf("races = %v, want 5 heats and nothing after", summaries(d))
	}
	for _, r := range d.Races {
		if !strings.HasPrefix(r.Flight, "Heat ") || r.Progression != "" {
			t.Errorf("race = %s", summary(r))
		}
	}
	if !reflect.DeepEqual(d.Notes.BeyondProgression, []string{"M-1x"}) {
		t.Errorf("BeyondProgression = %v", d.Notes.BeyondProgression)
	}
}

func TestHeatsLaterRoundsFollowTheFirstRound(t *testing.T) {
	r := Regatta{Events: []Event{
		event(1, "W-1x", 8, 100),
		event(2, "M-8+", 19, 200),
		event(3, "W-2x", 3, 300),
	}}
	d, err := Build(r, Options{Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, race := range d.Races {
		got = append(got, fmt.Sprintf("%d %s %s", race.Number, race.Class, race.Flight))
	}
	want := []string{
		"1 W-1x Heat 1", "2 W-1x Heat 2",
		"3 M-8+ Heat 1", "4 M-8+ Heat 2", "5 M-8+ Heat 3", "6 M-8+ Heat 4",
		"7 W-2x Final",
		"8 M-8+ Semi Final 1", "9 M-8+ Semi Final 2",
		"10 W-1x Final", "11 M-8+ Final",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("races =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestPetiteFinalsNeedHeats(t *testing.T) {
	if _, err := Build(Regatta{}, Options{PetiteFinals: true}); err == nil {
		t.Error("petite finals with flights should be an error")
	}
}

func TestOrdinal(t *testing.T) {
	for n, want := range map[int]string{
		1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 6: "6th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 23: "23rd", 101: "101st",
	} {
		if got := ordinal(n); got != want {
			t.Errorf("ordinal(%d) = %q, want %q", n, got, want)
		}
	}
}

// fourRaces is a regatta of four one-boat races.
func fourRaces() Regatta {
	return Regatta{Events: []Event{event(1, "W-1x", 1, 100), event(2, "M-1x", 1, 200), event(3, "W-2x", 1, 300), event(4, "M-2x", 1, 400)}}
}

func times(d Draft) []string {
	var out []string
	for _, r := range d.Races {
		out = append(out, r.Time)
	}
	return out
}

func TestTimingCenterOverridesAndBreaks(t *testing.T) {
	d, err := Build(fourRaces(), Options{
		FirstStart: "08:00",
		Center:     5 * time.Minute,
		Centers:    map[int]time.Duration{2: 10 * time.Minute},
		Breaks:     []Break{{After: 3, Length: 30 * time.Minute}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 1 to 2: the standard 5; from race 2 on the center is 10: 2 to 3 is
	// 10, and 3 to 4 is 10 plus a 30 minute break.
	if got, want := times(d), []string{"08:00", "08:05", "08:15", "08:55"}; !reflect.DeepEqual(got, want) {
		t.Errorf("times = %v, want %v", got, want)
	}
	if len(d.Notes.UnusedTiming) != 0 {
		t.Errorf("UnusedTiming = %v", d.Notes.UnusedTiming)
	}
}

func TestTimingBreaksAddUp(t *testing.T) {
	d, err := Build(fourRaces(), Options{
		FirstStart: "11:30",
		Center:     7 * time.Minute,
		Centers:    map[int]time.Duration{1: 3 * time.Minute},
		Breaks:     []Break{{After: 1, Length: 20 * time.Minute}, {After: 1, Length: 10 * time.Minute}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// After race 1: the 3 minute center plus both breaks; the 3 minutes
	// carry on to the races after.
	if got, want := times(d), []string{"11:30", "12:03", "12:06", "12:09"}; !reflect.DeepEqual(got, want) {
		t.Errorf("times = %v, want %v", got, want)
	}
}

func TestTimingUnusedRaceNumbers(t *testing.T) {
	d, err := Build(fourRaces(), Options{
		FirstStart: "09:00",
		Center:     5 * time.Minute,
		Centers:    map[int]time.Duration{9: time.Minute, 0: time.Minute},
		Breaks:     []Break{{After: 4, Length: time.Hour}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := times(d), []string{"09:00", "09:05", "09:10", "09:15"}; !reflect.DeepEqual(got, want) {
		t.Errorf("times = %v, want %v", got, want)
	}
	// Race 4 is the last: nothing follows its break.
	if want := []int{0, 4, 9}; !reflect.DeepEqual(d.Notes.UnusedTiming, want) {
		t.Errorf("UnusedTiming = %v, want %v", d.Notes.UnusedTiming, want)
	}
}

func TestTimingIgnoredWithoutAFirstStart(t *testing.T) {
	d, err := Build(fourRaces(), Options{Centers: map[int]time.Duration{9: time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	if got := times(d); !reflect.DeepEqual(got, []string{"", "", "", ""}) || d.Notes.UnusedTiming != nil {
		t.Errorf("times = %v, unused = %v", got, d.Notes.UnusedTiming)
	}
}

func TestTimingRejectsBadLengths(t *testing.T) {
	base := Options{FirstStart: "09:00", Center: 5 * time.Minute}
	zeroCenter := base
	zeroCenter.Centers = map[int]time.Duration{2: 0}
	if _, err := Build(fourRaces(), zeroCenter); err == nil {
		t.Error("a zero center override should be an error")
	}
	noLength := base
	noLength.Breaks = []Break{{After: 2}}
	if _, err := Build(fourRaces(), noLength); err == nil {
		t.Error("a break without a length should be an error")
	}
}

// A center change holds until the next one: a 5 minute center, a 61 minute
// break after race 50, then 7 minutes from race 51 to the end.
func TestTimingCenterChangeCarriesOn(t *testing.T) {
	races := make([]Race, 55)
	for i := range races {
		races[i].Number = i + 1
	}
	o := Options{
		FirstStart: "08:00",
		Center:     5 * time.Minute,
		Centers:    map[int]time.Duration{51: 7 * time.Minute},
		Breaks:     []Break{{After: 50, Length: 61 * time.Minute}},
	}
	if unused := o.schedule(races); len(unused) != 0 {
		t.Fatalf("unused = %v", unused)
	}
	at := func(n int) time.Time {
		tm, _ := time.Parse("15:04", races[n-1].Time)
		return tm
	}
	if got := at(50).Sub(at(49)); got != 5*time.Minute {
		t.Errorf("49 to 50 = %v, want the standard 5m", got)
	}
	if got := at(51).Sub(at(50)); got != 66*time.Minute {
		t.Errorf("50 to 51 = %v, want 5m + the 61m break", got)
	}
	for n := 52; n <= 55; n++ {
		if got := at(n).Sub(at(n - 1)); got != 7*time.Minute {
			t.Errorf("%d to %d = %v, want the 7m change carried on", n-1, n, got)
		}
	}
}
