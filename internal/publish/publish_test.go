package publish

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/comagnaw/regattaClock/internal/filesystem"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

func sampleSchedule() *store.Schedule {
	return &store.Schedule{
		Name: "Fall Classic",
		Date: "2026-10-03",
		Races: []store.ScheduleRace{
			{
				RaceNumber: 1,
				BoatClass:  "Varsity 8",
				FlightInfo: "Heat 1",
				Lanes: map[int]store.ScheduleEntry{
					1: {SchoolName: "Robinson"},
					2: {SchoolName: "Gloucester", AdditionalInfo: "Combined"},
				},
			},
			{RaceNumber: 2, BoatClass: "Novice 4"},
		},
	}
}

func approvedResult() store.RaceResult {
	approvedAt := time.Date(2026, 10, 3, 9, 30, 0, 0, time.UTC)
	return store.RaceResult{
		RaceNumber:  1,
		WinningTime: "06:00.0",
		Approved:    true,
		ApprovedAt:  &approvedAt,
		UpdatedAt:   approvedAt,
		Rows: []store.LapRow{
			{Lane: 1, Place: "1", Time: "06:00.0"},
			{Lane: 2, Place: "2", Time: "06:05.0"},
		},
	}
}

func TestBuildView_ApprovedFilter(t *testing.T) {
	fin := &store.FinishLog{Races: map[int]store.RaceResult{
		1: approvedResult(),
		2: {RaceNumber: 2, WinningTime: "05:00.0", Approved: false},
	}}

	got := BuildView(sampleSchedule(), fin)
	if len(got) != 1 || got[0].RaceNumber != 1 {
		t.Fatalf("BuildView() = %+v, want only the approved race", got)
	}
}

func TestBuildView_RaceMissingFromSchedule(t *testing.T) {
	fin := &store.FinishLog{Races: map[int]store.RaceResult{
		99: {RaceNumber: 99, WinningTime: "05:00.0", Approved: true},
	}}

	if got := BuildView(sampleSchedule(), fin); len(got) != 0 {
		t.Errorf("BuildView() = %+v, want nothing (race 99 is not on the schedule)", got)
	}
}

func TestBuildView_RowJoinHitAndMiss(t *testing.T) {
	fin := &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult()}}

	got := BuildView(sampleSchedule(), fin)
	if len(got) != 1 || len(got[0].Rows) != 2 {
		t.Fatalf("BuildView() = %+v", got)
	}

	byLane := map[string]Row{}
	for _, row := range got[0].Rows {
		byLane[row.Lane] = row
	}
	if got := byLane["1"].School; got != "Robinson" {
		t.Errorf("lane 1 school = %q, want Robinson (join hit)", got)
	}
	if got := byLane["2"].AdditionalInfo; got != "Combined" {
		t.Errorf("lane 2 additional info = %q, want Combined (join hit)", got)
	}
}

func TestBuildView_UnassignedLaneAndStaleLaneJoinMiss(t *testing.T) {
	fin := &store.FinishLog{Races: map[int]store.RaceResult{
		1: {
			RaceNumber:  1,
			WinningTime: "06:00.0",
			Approved:    true,
			Rows: []store.LapRow{
				{Lane: 0, Place: "DNS", Time: ""},       // never assigned a lane
				{Lane: 6, Place: "DQ", Time: "06:10.0"}, // lane not on the schedule (join miss)
			},
		},
	}}

	got := BuildView(sampleSchedule(), fin)
	if len(got) != 1 || len(got[0].Rows) != 2 {
		t.Fatalf("BuildView() = %+v", got)
	}

	var unassigned, staleLane Row
	for _, row := range got[0].Rows {
		switch row.Place {
		case "DNS":
			unassigned = row
		case "DQ":
			staleLane = row
		}
	}
	if unassigned.Lane != "" || unassigned.School != "" {
		t.Errorf("unassigned lane row = %+v, want empty Lane and School", unassigned)
	}
	if staleLane.Lane != "6" || staleLane.School != "" {
		t.Errorf("stale-lane row = %+v, want Lane=6, School empty (no schedule entry for lane 6)", staleLane)
	}
}

func TestBuildView_DQDNFDNSRowsPassThrough(t *testing.T) {
	fin := &store.FinishLog{Races: map[int]store.RaceResult{
		1: {
			RaceNumber:  1,
			WinningTime: "06:00.0",
			Approved:    true,
			Rows: []store.LapRow{
				{Lane: 1, Place: "DQ"},
				{Lane: 2, Place: "DNF"},
			},
		},
	}}

	got := BuildView(sampleSchedule(), fin)
	places := map[string]bool{}
	for _, row := range got[0].Rows {
		places[row.Place] = true
	}
	if !places["DQ"] || !places["DNF"] {
		t.Errorf("rows = %+v, want DQ and DNF to pass through unchanged", got[0].Rows)
	}
}

// TestBuildView_DQRowKeepsTime: a DQ'd boat's split and time reach the
// published results - coaches want how it finished even though it has no
// place.
func TestBuildView_DQRowKeepsTime(t *testing.T) {
	fin := &store.FinishLog{Races: map[int]store.RaceResult{
		1: {
			RaceNumber:  1,
			WinningTime: "06:00.0",
			Approved:    true,
			Rows: []store.LapRow{
				{Lane: 2, Place: "1", Split: "00:00.0", Time: "06:00.0"},
				{Lane: 1, Place: "DQ", Split: "00:03.1", Time: "06:03.1"},
			},
		},
	}}

	got := BuildView(sampleSchedule(), fin)
	if len(got) != 1 || len(got[0].Rows) != 2 {
		t.Fatalf("BuildView() = %+v", got)
	}
	dq := got[0].Rows[1]
	if dq.Place != "DQ" || dq.Lane != "1" || dq.Split != "00:03.1" || dq.Time != "06:03.1" {
		t.Errorf("DQ row = %+v, want DQ for lane 1 with split 00:03.1 and time 06:03.1", dq)
	}
}

func TestRevision_StableAcrossUpdatedAtOnlyRewrite(t *testing.T) {
	base := BuildView(sampleSchedule(), &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult()}})[0]

	touched := approvedResult()
	touched.UpdatedAt = touched.UpdatedAt.Add(time.Hour)
	after := BuildView(sampleSchedule(), &store.FinishLog{Races: map[int]store.RaceResult{1: touched}})[0]

	if base.Revision != after.Revision {
		t.Errorf("Revision changed on an UpdatedAt-only rewrite: %q -> %q", base.Revision, after.Revision)
	}
}

func TestRevision_ChangesOnVisibleEdit(t *testing.T) {
	base := BuildView(sampleSchedule(), &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult()}})[0]

	edited := approvedResult()
	edited.Rows[0].Place = "2"
	edited.Rows[1].Place = "1"
	after := BuildView(sampleSchedule(), &store.FinishLog{Races: map[int]store.RaceResult{1: edited}})[0]

	if base.Revision == after.Revision {
		t.Error("Revision did not change after a place edit")
	}
}

func TestRevision_OrderIndependent(t *testing.T) {
	forward := PublishableRace{
		Title:       "Race 1",
		WinningTime: "06:00.0",
		Rows: []Row{
			{Place: "1", Lane: "1", School: "Robinson", Time: "06:00.0"},
			{Place: "2", Lane: "2", School: "Gloucester", Time: "06:05.0"},
		},
	}
	reversed := forward
	reversed.Rows = []Row{forward.Rows[1], forward.Rows[0]}

	if Revision(forward) != Revision(reversed) {
		t.Error("Revision depends on row order, want it order-independent")
	}
}

func TestRenderText(t *testing.T) {
	pr := PublishableRace{
		Title: "Race 1: W-N-4+ Heat 1",
		Rows: []Row{
			{Place: "1", Lane: "1", School: "Robinson", Time: "07:26.8"},
			{Place: "2", Lane: "2", School: "", Time: "07:29.9"},
		},
	}
	want := "Race 1: W-N-4+ Heat 1 Results\n1 - Robinson 07:26.8\n2 - — 07:29.9\n"
	if got := RenderText(pr); got != want {
		t.Errorf("RenderText() = %q, want %q", got, want)
	}
}

func TestIsStale(t *testing.T) {
	// IsStale recomputes Revision(pr) itself rather than trusting pr.Revision
	// (race-state-machine.md's own sketch), so the "matches" case needs the
	// actual current hash, not an arbitrary placeholder.
	pr := PublishableRace{RaceNumber: 1, Title: "Race 1", WinningTime: "06:00.0"}
	current := Revision(pr)

	if !IsStale(map[int]string{}, pr) {
		t.Error("IsStale() = false with nothing published yet, want true")
	}
	if IsStale(map[int]string{1: current}, pr) {
		t.Error("IsStale() = true when the published revision matches, want false")
	}
	if !IsStale(map[int]string{1: "old"}, pr) {
		t.Error("IsStale() = false when the published revision is stale, want true")
	}
}

func TestScheduleView_EveryRaceInOrderNoResults(t *testing.T) {
	sch := sampleSchedule()
	sch.Races[0], sch.Races[1] = sch.Races[1], sch.Races[0] // out of order on disk

	got := ScheduleView(sch)
	if len(got) != 2 || got[0].RaceNumber != 1 || got[1].RaceNumber != 2 {
		t.Fatalf("ScheduleView() = %+v, want races 1, 2 in order", got)
	}
	if got[0].Rows != nil || got[0].Revision != "" {
		t.Errorf("race 1 = %+v, want schedule fields only (no Rows, no Revision)", got[0])
	}
	if got[0].BoatClass != "Varsity 8" || got[0].FlightInfo != "Heat 1" {
		t.Errorf("race 1 class/flight = %q/%q", got[0].BoatClass, got[0].FlightInfo)
	}
	if ScheduleView(nil) != nil {
		t.Error("ScheduleView(nil) != nil")
	}
}

func TestBuildView_CarriesFullLaneMapAndSplit(t *testing.T) {
	res := approvedResult()
	res.Rows = []store.LapRow{{Lane: 1, Place: "1", Split: "03:00.0", Time: "06:00.0"}} // lane 2 never timed
	got := BuildView(sampleSchedule(), &store.FinishLog{Races: map[int]store.RaceResult{1: res}})[0]

	if got.Lanes[2].SchoolName != "Gloucester" {
		t.Errorf("Lanes[2] = %+v, want the untimed lane's schedule entry kept", got.Lanes[2])
	}
	if got.Rows[0].Split != "03:00.0" {
		t.Errorf("Rows[0].Split = %q, want 03:00.0", got.Rows[0].Split)
	}
}

func TestRevision_ChangesOnSplitEdit(t *testing.T) {
	base := BuildView(sampleSchedule(), &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult()}})[0]

	edited := approvedResult()
	edited.Rows[0].Split = "02:59.0"
	after := BuildView(sampleSchedule(), &store.FinishLog{Races: map[int]store.RaceResult{1: edited}})[0]

	if base.Revision == after.Revision {
		t.Error("Revision did not change after a split edit")
	}
}

// oldRevision is Revision as it was before the progression, note and lane
// extras were published: a race without any of them must keep this value, so
// an upgrade does not ask to republish every race.
func oldRevision(pr PublishableRace) string {
	rows := append([]Row(nil), pr.Rows...)
	sort.Slice(rows, func(i, j int) bool { return laneSortKey(rows[i].Lane) < laneSortKey(rows[j].Lane) })
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%s\x1d", pr.Title, pr.WinningTime)
	for _, row := range rows {
		fmt.Fprintf(&b, "%s\x1e%s\x1e%s\x1e%s\x1e%s\x1d", row.Place, row.Lane, row.School, row.Split, row.Time)
	}
	return filesystem.HashBytes([]byte(b.String()))[:16]
}

func TestRevision_ExtrasOnlyWhenPresent(t *testing.T) {
	pr := PublishableRace{Title: "Race 1 - W-2x", WinningTime: "06:00.0",
		Lanes: map[int]store.ScheduleEntry{1: {SchoolName: "Snoopy"}},
		Rows:  []Row{{Place: "1", Lane: "1", School: "Snoopy", Time: "06:00.0"}}}
	if Revision(pr) != oldRevision(pr) {
		t.Fatal("a race with no progression, note or lane extras changed revision")
	}
	seed := 4
	for name, change := range map[string]func(*PublishableRace){
		"progression": func(p *PublishableRace) { p.Progression = "2 to Advance" },
		"note":        func(p *PublishableRace) { p.Note = "Restarted" },
		"seed": func(p *PublishableRace) {
			p.Lanes = map[int]store.ScheduleEntry{1: {SchoolName: "Snoopy", Seed: &seed}}
		},
		"exhibition": func(p *PublishableRace) {
			p.Lanes = map[int]store.ScheduleEntry{1: {SchoolName: "Snoopy", Status: store.StatusExhibition}}
		},
		"athletes": func(p *PublishableRace) {
			p.Lanes = map[int]store.ScheduleEntry{1: {SchoolName: "Snoopy", Athletes: "Brown"}}
		},
	} {
		p := pr
		change(&p)
		if Revision(p) == Revision(pr) {
			t.Errorf("Revision unchanged by %s", name)
		}
	}
}

func TestBuildView_CarriesProgressionAndNote(t *testing.T) {
	sch := &store.Schedule{Name: "R", Date: "2026-05-01", Races: []store.ScheduleRace{{
		RaceNumber: 1, BoatClass: "W-2x", Progression: "2 to Advance",
		Lanes: map[int]store.ScheduleEntry{1: {SchoolName: "Snoopy"}}}}}
	fin := &store.FinishLog{Races: map[int]store.RaceResult{1: {RaceNumber: 1, Approved: true, Note: "Restarted",
		Rows: []store.LapRow{{Lane: 1, Place: "1", Time: "06:00.0"}}}}}
	got := BuildView(sch, fin)
	if len(got) != 1 || got[0].Progression != "2 to Advance" || got[0].Note != "Restarted" {
		t.Errorf("BuildView = %+v", got)
	}
	if sv := ScheduleView(sch); sv[0].Progression != "2 to Advance" {
		t.Errorf("ScheduleView progression = %q", sv[0].Progression)
	}
}

func TestBuildView_CancelledRaceHasNoResults(t *testing.T) {
	res := approvedResult() // timing recorded before the cancellation
	res.Approved, res.ApprovedAt = false, nil
	res.Cancelled = &store.Cancellation{Reason: store.CancelWeather}
	fin := &store.FinishLog{Races: map[int]store.RaceResult{1: res}}

	got := BuildView(sampleSchedule(), fin)
	if len(got) != 1 {
		t.Fatalf("BuildView() = %+v, want the cancelled race", got)
	}
	pr := got[0]
	if pr.Cancelled == nil || pr.Cancelled.Reason != store.CancelWeather || len(pr.Rows) != 0 ||
		pr.WinningTime != "" || len(pr.Lanes) != 2 {
		t.Errorf("cancelled race = %+v, want its cancellation and lanes, no results", pr)
	}
}

func TestRevision_CoversCancellation(t *testing.T) {
	base := PublishableRace{Title: "Race 2"}
	weather := base
	weather.Cancelled = &store.Cancellation{Reason: store.CancelWeather}
	water := base
	water.Cancelled = &store.Cancellation{Reason: store.CancelWater}
	noted := base
	noted.Cancelled = &store.Cancellation{Reason: store.CancelWeather, Note: "lightning"}
	at := weather
	at.Cancelled = &store.Cancellation{Reason: store.CancelWeather, At: time.Now()}

	revs := map[string]bool{}
	for _, pr := range []PublishableRace{base, weather, water, noted} {
		revs[Revision(pr)] = true
	}
	if len(revs) != 4 {
		t.Errorf("revisions not all distinct: %v", revs)
	}
	if Revision(at) != Revision(weather) {
		t.Error("the cancellation's time moved the revision; only what the public sees should")
	}
	if Revision(base) != oldRevision(base) {
		t.Error("a race that was never cancelled changed revision")
	}
}

// Setting a dead heat changes the published places, so the race's revision
// moves and a published race shows Re-publish.
func TestRevision_MovesWithDeadHeatPlaces(t *testing.T) {
	before := PublishableRace{RaceNumber: 1, Title: "Race 1", WinningTime: "06:00.0", Rows: []Row{
		{Place: "1", Lane: "1", Time: "06:00.0"}, {Place: "2", Lane: "2", Time: "06:01.5"},
		{Place: "3", Lane: "3", Time: "06:01.8"}, {Place: "4", Lane: "4", Time: "06:04.0"},
	}}
	tied := before
	tied.Rows = []Row{
		{Place: "1", Lane: "1", Time: "06:00.0"}, {Place: "2", Lane: "2", Time: "06:01.5"},
		{Place: "2", Lane: "3", Time: "06:01.5"}, {Place: "4", Lane: "4", Time: "06:04.0"},
	}
	if Revision(before) == Revision(tied) {
		t.Error("a dead heat should change the race's revision")
	}
}

// TestBuildView_PublishedTitleKeepsItsForm - the app titles a race "#1 09:00
// Varsity 8 Heat 1" (reader.RaceData.RaceTitle), but published results keep
// "Race 1 - Varsity 8 - Heat 1" (PublishedTitle): the form every published
// file and the archive carry. Revision fingerprints that title, so the new
// app title - scheduled time included - does not move a published race's
// revision and turn its Published button to Re-publish.
func TestBuildView_PublishedTitleKeepsItsForm(t *testing.T) {
	sch := sampleSchedule()
	sch.Races[0].ScheduledTime = "09:00 AM"
	fin := &store.FinishLog{Races: map[int]store.RaceResult{1: approvedResult()}}
	got := BuildView(sch, fin)
	if len(got) != 1 {
		t.Fatalf("BuildView() = %+v, want one race", got)
	}
	if got[0].Title != "Race 1 - Varsity 8 - Heat 1" {
		t.Errorf("published title = %q, want the unchanged %q", got[0].Title, "Race 1 - Varsity 8 - Heat 1")
	}
	before := Revision(got[0])
	sch.Races[0].ScheduledTime = "13:00"
	if after := Revision(BuildView(sch, fin)[0]); after != before {
		t.Errorf("a scheduled-time change moved the revision %s -> %s; the published title has no time", before, after)
	}
}
