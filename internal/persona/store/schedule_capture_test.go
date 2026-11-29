package store

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/comagnaw/regattaClock/internal/reader"
)

func captureSchedule() *Schedule {
	seed := 17
	return &Schedule{Name: "Capture", Date: "2026-04-18", Races: []ScheduleRace{{
		RaceNumber: 1, BoatClass: "W-1-4+", FlightInfo: "Heat 1", BoatCount: 2, Progression: "3 to Semi Finals",
		Lanes: map[int]ScheduleEntry{
			1: {SchoolName: "Snoopy", AdditionalInfo: "17", Seed: &seed},
			2: {SchoolName: "Linus", AdditionalInfo: "Exhibition", Status: StatusExhibition, Athletes: "Van Pelt"},
		},
	}}}
}

func TestScheduleFromRegattaData_CopiesCapturedFields(t *testing.T) {
	seed := 8
	rd := reader.NewRegattaData()
	rd.Races = []reader.RaceData{{RaceNumber: 1, BoatClass: "W-2x", Progression: "2 to Final", Lanes: map[int]reader.RaceEntry{
		3: {SchoolName: "Lucy", AdditionalInfo: "8 Exhibition", Status: reader.StatusExhibition, Seed: &seed,
			Athletes: "Van Pelt", SourceHeat: "Heat 2", EntryEvent: "W-Jr-2x"},
	}}}
	sch := ScheduleFromRegattaData(rd)
	r := sch.Races[0]
	e := r.Lanes[3]
	if r.Progression != "2 to Final" || e.Status != StatusExhibition || e.Seed == nil || *e.Seed != 8 ||
		e.Athletes != "Van Pelt" || e.SourceHeat != "Heat 2" || e.EntryEvent != "W-Jr-2x" {
		t.Errorf("schedule race = %+v, lane = %+v", r, e)
	}
}

func TestContentHash_CoversCapturedFields(t *testing.T) {
	base := captureSchedule().ContentHash()
	for name, change := range map[string]func(*Schedule){
		"progression": func(s *Schedule) { s.Races[0].Progression = "2 to Final" },
		"seed": func(s *Schedule) {
			n := 9
			e := s.Races[0].Lanes[1]
			e.Seed = &n
			s.Races[0].Lanes[1] = e
		},
		"athletes": func(s *Schedule) {
			e := s.Races[0].Lanes[2]
			e.Athletes = "Brown"
			s.Races[0].Lanes[2] = e
		},
	} {
		s := captureSchedule()
		change(s)
		if s.ContentHash() == base {
			t.Errorf("ContentHash unchanged after a %s change", name)
		}
	}
}

// An exhibition status and the parsed info parts are read from
// AdditionalInfo, already in the lane map: a schedule saved before they were
// read hashes the same, so an upgrade marks no committed result stale.
func TestLaneMapHash_IgnoresCapturedFields(t *testing.T) {
	s := captureSchedule()
	plain := ScheduleRace{RaceNumber: 1, Lanes: map[int]ScheduleEntry{
		1: {SchoolName: "Snoopy", AdditionalInfo: "17"},
		2: {SchoolName: "Linus", AdditionalInfo: "Exhibition"},
	}}
	if s.Races[0].LaneMapHash() != plain.LaneMapHash() {
		t.Error("LaneMapHash changed by the exhibition status or the parsed info parts")
	}
	scratched := plain
	scratched.Lanes = map[int]ScheduleEntry{1: {SchoolName: "Snoopy", AdditionalInfo: "17", Status: StatusScratched}}
	if scratched.LaneMapHash() == plain.LaneMapHash() {
		t.Error("a scratch must still change LaneMapHash")
	}
}

func TestSchedule_CapturedFieldsOmittedWhenEmpty(t *testing.T) {
	data, err := json.Marshal(ScheduleRace{RaceNumber: 1, Lanes: map[int]ScheduleEntry{1: {SchoolName: "Snoopy"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Progression", "Seed", "Athletes", "SourceHeat", "EntryEvent"} {
		if strings.Contains(string(data), f) {
			t.Errorf("empty %s written: %s", f, data)
		}
	}
}
