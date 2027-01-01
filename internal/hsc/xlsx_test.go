package hsc

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/schools"
)

// writeAndRead writes d to a temporary .xlsx and reads it back the way the
// RD's import does.
func writeAndRead(t *testing.T, d Draft) *reader.RegattaData {
	t.Helper()
	path := filepath.Join(t.TempDir(), "draft.xlsx")
	if err := d.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadExcelFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestWriteReadsBackThroughTheReader(t *testing.T) {
	ev := event(1, "M-1x", 7, 100)
	ev.Entries[0].Stroke = "E. Prentice"
	r := Regatta{
		Name:   "Test Spring Regatta",
		Date:   time.Date(2026, 3, 21, 0, 0, 0, 0, time.UTC),
		Events: []Event{ev, event(2, "W-Jr-2x", 2, 200)},
	}
	d, err := Build(r, Options{Seeds: map[int]int{101: 1}, FirstStart: "08:00", Center: 8 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	got := writeAndRead(t, d)

	if got.Name != "Test Spring Regatta" || got.Date != "Saturday, March 21, 2026" {
		t.Errorf("name, date = %q, %q", got.Name, got.Date)
	}
	if len(got.Races) != len(d.Races) {
		t.Fatalf("races read = %d, want %d", len(got.Races), len(d.Races))
	}
	for i, want := range d.Races {
		race := got.Races[i]
		if race.RaceNumber != want.Number || race.ScheduledTime != want.Time ||
			race.BoatClass != want.Class || race.FlightInfo != want.Flight || race.Progression != "" {
			t.Errorf("race %d read as #%d %q %q %q %q", want.Number, race.RaceNumber, race.ScheduledTime,
				race.BoatClass, race.FlightInfo, race.Progression)
		}
		if race.BoatCount != want.Boats() {
			t.Errorf("race %d boats = %d, want %d", want.Number, race.BoatCount, want.Boats())
		}
		for lane := 1; lane <= Lanes; lane++ {
			w, e := want.Lanes[lane], race.Lanes[lane]
			if e.SchoolName != w.School || e.AdditionalInfo != w.Info || e.Athletes != w.Rower {
				t.Errorf("race %d lane %d read as %q / %q / %q, want %q / %q / %q", want.Number, lane,
					e.SchoolName, e.AdditionalInfo, e.Athletes, w.School, w.Info, w.Rower)
			}
		}
	}

	// Flights aren't ranked: the ranking doesn't print.
	if got.Races[0].Lanes[3].Seed != nil {
		t.Errorf("a flight printed a ranking")
	}
	// With heats it does, and is read as data, not just text; an unranked
	// lane has none.
	hd, err := Build(Regatta{Events: []Event{event(3, "W-1x", 3, 300)}}, Options{Seeds: map[int]int{301: 1}, Heats: true})
	if err != nil {
		t.Fatal(err)
	}
	heats := writeAndRead(t, hd)
	seeded := heats.Races[0].Lanes[3]
	if seeded.Seed == nil || *seeded.Seed != 1 || seeded.Status != reader.StatusOK {
		t.Errorf("seeded lane = %+v, want seed 1", seeded)
	}
	if heats.Races[0].Lanes[4].Seed != nil {
		t.Errorf("unseeded lane read a seed")
	}
	if got := got.Races[0].RaceTitle(); got != "#1 08:00 M-1x Flight 1" {
		t.Errorf("RaceTitle = %q", got)
	}
}

func TestWriteBlankTimesAndDate(t *testing.T) {
	d, err := Build(Regatta{Name: "Undated", Events: []Event{event(1, "W-1x", 1, 100)}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := writeAndRead(t, d)
	if got.Date != "" || len(got.Races) != 1 || got.Races[0].ScheduledTime != "" {
		t.Errorf("read %q, %+v", got.Date, got.Races)
	}
}

func TestWriteSheetLayout(t *testing.T) {
	d, err := Build(Regatta{Name: "Layout", Events: []Event{event(1, "W-1x", 2, 100)}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := d.Write(&buf); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if got := f.GetSheetList(); len(got) != 1 || got[0] != common.HeatSheetName {
		t.Errorf("sheets = %v, want only %q", got, common.HeatSheetName)
	}
	want := map[string]string{
		"A1": "Layout Heat Sheet", "A4": "#", "B4": "Time", "C4": "Race", "D4": "Lane 1", "I4": "Lane 6",
		"A5": "1", "C5": "W-1x", "F5": "Lakeside Crew", "G5": "Hillview High School", "F7": "S1. Rower",
	}
	for cell, v := range want {
		if got, _ := f.GetCellValue(common.HeatSheetName, cell); got != v {
			t.Errorf("%s = %q, want %q", cell, got, v)
		}
	}
	// No formulas anywhere: the sheet is plain values.
	rows, _ := f.GetRows(common.HeatSheetName)
	for r := range rows {
		for c := range rows[r] {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			if fo, _ := f.GetCellFormula(common.HeatSheetName, cell); fo != "" {
				t.Errorf("%s has a formula %q", cell, fo)
			}
		}
	}
}

func TestWriteFileBadPath(t *testing.T) {
	d := Draft{Name: "x"}
	if err := d.WriteFile(filepath.Join(t.TempDir(), "missing", "draft.xlsx")); err == nil {
		t.Error("writing into a folder that doesn't exist should be an error")
	}
}

// TestRealCaptures drafts each RC download saved under the git-ignored
// internal/regattacentral/testdata (bulk.json plus entries-*.json, in that
// folder or a subfolder) and checks every entry RC has racing lands on the
// sheet exactly once, read back through the reader. It skips where no
// download is present, as in CI. HSC_SCHOOLS may name a schools.json to
// match against, and HSC_DRAFT_OUT a folder to save each draft in, to open in
// Excel. Drafts hold rower names: keep them out of the repository.
func TestRealCaptures(t *testing.T) {
	root := filepath.Join("..", "regattacentral", "testdata")
	dirs, _ := filepath.Glob(filepath.Join(root, "*", "bulk.json"))
	if _, err := os.Stat(filepath.Join(root, "bulk.json")); err == nil {
		dirs = append(dirs, filepath.Join(root, "bulk.json"))
	}
	if len(dirs) == 0 {
		t.Skip("no RC downloads in internal/regattacentral/testdata")
	}
	var opts Options
	if p := os.Getenv("HSC_SCHOOLS"); p != "" {
		list, err := schools.Load(p)
		if err != nil {
			t.Fatal(err)
		}
		opts.Schools = list
	}
	for _, bulk := range dirs {
		dir := filepath.Dir(bulk)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			r, err := LoadCapture(dir)
			if err != nil {
				t.Fatal(err)
			}
			heats := opts
			heats.Heats, heats.PetiteFinals = true, true
			hd, err := Build(r, heats)
			if err != nil {
				t.Fatal(err)
			}
			if back := writeAndRead(t, hd); len(back.Races) != len(hd.Races) {
				t.Errorf("heats draft: read back %d races, wrote %d", len(back.Races), len(hd.Races))
			}
			t.Logf("%s with heats: %d races, %d beyond the progression reference", r.Name, len(hd.Races),
				len(hd.Notes.BeyondProgression))

			d, err := Build(r, opts)
			if err != nil {
				t.Fatal(err)
			}
			racing := map[int]bool{}
			for _, ev := range r.Events {
				for _, e := range ev.Entries {
					if !e.Scratched {
						racing[e.ID] = true
					}
				}
			}
			placed := map[int]int{}
			boats := 0
			for _, race := range d.Races {
				for lane := 1; lane <= Lanes; lane++ {
					if id := race.Lanes[lane].EntryID; id != 0 {
						placed[id]++
						boats++
					}
				}
			}
			for id := range racing {
				if placed[id] != 1 {
					t.Errorf("entry %d placed %d times, want once", id, placed[id])
				}
			}
			if boats != len(racing) {
				t.Errorf("boats on the sheet = %d, RC entries racing = %d", boats, len(racing))
			}
			if out := os.Getenv("HSC_DRAFT_OUT"); out != "" {
				if err := d.WriteFile(filepath.Join(out, r.Name+" draft.xlsx")); err != nil {
					t.Fatal(err)
				}
			}
			got := writeAndRead(t, d)
			read := 0
			for _, race := range got.Races {
				read += race.BoatCount
			}
			if len(got.Races) != len(d.Races) || read != boats {
				t.Errorf("read back %d races / %d boats, wrote %d / %d", len(got.Races), read, len(d.Races), boats)
			}
			t.Logf("%s: %d events, %d races, %d boats; %d scratched, %d empty events, %d unknown schools, %d one-boat races",
				r.Name, len(r.Events), len(d.Races), boats, len(d.Notes.Scratched), len(d.Notes.EmptyEvents),
				len(d.Notes.UnknownSchools), len(d.Notes.SingleBoatRaces))
		})
	}
}

func TestWriteHeatsReadsBack(t *testing.T) {
	r := Regatta{Name: "Heats Day", Events: []Event{event(1, "M-8+", 20, 100), event(2, "W-1x", 4, 200)}}
	d, err := Build(r, Options{Heats: true, PetiteFinals: true, FirstStart: "08:00", Center: 6 * time.Minute,
		Breaks: []Break{{After: 5, Length: 45 * time.Minute}}})
	if err != nil {
		t.Fatal(err)
	}
	got := writeAndRead(t, d)
	if len(got.Races) != len(d.Races) {
		t.Fatalf("races read = %d, want %d", len(got.Races), len(d.Races))
	}
	for i, want := range d.Races {
		race := got.Races[i]
		// The app reads a placeholder's place as a school until the RD
		// writes in the boat, so it counts every filled lane.
		lanes := 0
		for _, l := range want.Lanes[1:] {
			if l.School != "" {
				lanes++
			}
		}
		if race.FlightInfo != want.Flight || race.Progression != want.Progression ||
			race.ScheduledTime != want.Time || race.BoatCount != lanes {
			t.Errorf("race %d read as %q [%q] %q %d boats, want %q [%q] %q %d", want.Number,
				race.FlightInfo, race.Progression, race.ScheduledTime, race.BoatCount,
				want.Flight, want.Progression, want.Time, lanes)
		}
	}
	// A later round's lanes have the place in the school row and the race
	// it comes from under it.
	final := got.Races[len(got.Races)-1]
	if l := final.Lanes[3]; final.FlightInfo != "Grand Final" || l.SchoolName != "1st" || l.AdditionalInfo != "Semi Final 1" {
		t.Errorf("final read as %q, lane 3 %+v", final.FlightInfo, l)
	}
	if got.Races[0].Progression != "Top 3 to Semi Final" {
		t.Errorf("heat 1 progression = %q", got.Races[0].Progression)
	}
	// Race 6 follows the 45 minute break after race 5.
	if t6 := got.Races[5].ScheduledTime; t6 != "09:15" {
		t.Errorf("race 6 starts %q, want 09:15 (08:24 + 6 + 45)", t6)
	}
}

// Breaks after the same race are one bar; a break after the last race or a
// race the draft doesn't have gets none.
func TestBreakBars(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "M-1x", 1, 100), event(2, "W-1x", 1, 200), event(3, "M-2x", 1, 300)}}
	breaks := []Break{
		{After: 2, Length: 10 * time.Minute}, {After: 1, Length: 30 * time.Minute},
		{After: 2, Length: 5 * time.Minute}, {After: 3, Length: time.Hour}, {After: 9, Length: time.Hour},
	}
	d, err := Build(r, Options{FirstStart: "08:00", Center: 5 * time.Minute, Breaks: breaks})
	if err != nil {
		t.Fatal(err)
	}
	want := []BreakBar{
		{After: 1, Length: 30 * time.Minute, Start: "08:05", End: "08:35"},
		{After: 2, Length: 15 * time.Minute, Start: "08:40", End: "08:55"},
	}
	if !reflect.DeepEqual(d.Breaks, want) {
		t.Errorf("bars = %+v, want %+v", d.Breaks, want)
	}
	if got := breakText(d.Breaks[0]); got != "Break  08:05 - 08:35  (30 min)" {
		t.Errorf("text = %q", got)
	}

	// Without a first start the bars still show, with no times.
	d, err = Build(r, Options{Breaks: breaks})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Breaks) != 2 || d.Breaks[0].Start != "" || breakText(d.Breaks[0]) != "Break  (30 min)" {
		t.Errorf("untimed bars = %+v", d.Breaks)
	}
}

// A bar is three rows merged across the sheet, white on blue-teal, between
// its race and the next; the races still read back, around it.
func TestWriteBreakBar(t *testing.T) {
	r := Regatta{Events: []Event{event(1, "M-1x", 1, 100), event(2, "W-1x", 1, 200)}}
	d, err := Build(r, Options{FirstStart: "08:00", Center: 5 * time.Minute, Breaks: []Break{{After: 1, Length: 20 * time.Minute}}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "draft.xlsx")
	if err := d.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sh := common.HeatSheetName

	// Race 1 is rows 5-7, the bar 8-10, race 2 from 11.
	merges, _ := f.GetMergeCells(sh)
	found := false
	for _, m := range merges {
		if m.GetStartAxis() == "A8" && m.GetEndAxis() == "I10" {
			found = true
		}
	}
	if !found {
		t.Errorf("no A8:I10 bar among merges")
	}
	if v, _ := f.GetCellValue(sh, "A8"); v != "Break  08:05 - 08:25  (20 min)" {
		t.Errorf("bar text = %q", v)
	}
	if v, _ := f.GetCellValue(sh, "A11"); v != "2" {
		t.Errorf("A11 = %q, want race 2 after the bar", v)
	}
	id, _ := f.GetCellStyle(sh, "A8")
	st, err := f.GetStyle(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Fill.Color) == 0 || !strings.EqualFold(st.Fill.Color[0], breakFill) || st.Font == nil || !strings.EqualFold(st.Font.Color, "FFFFFF") {
		t.Errorf("bar style fill %v font %+v, want white on %s", st.Fill.Color, st.Font, breakFill)
	}

	got := writeAndRead(t, d)
	if len(got.Races) != 2 || got.Races[1].RaceNumber != 2 || got.Races[1].ScheduledTime != "08:25" {
		t.Errorf("read back %d races, race 2 %+v", len(got.Races), got.Races[len(got.Races)-1].ScheduledTime)
	}
}

// The race column - class, flight, progression - is centred, like the lanes.
func TestWriteRaceColumnCentred(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-1x", 1, 100)}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "draft.xlsx")
	if err := d.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, cell := range []string{"C5", "C6", "C7"} {
		id, _ := f.GetCellStyle(common.HeatSheetName, cell)
		st, err := f.GetStyle(id)
		if err != nil {
			t.Fatal(err)
		}
		if st.Alignment == nil || st.Alignment.Horizontal != "center" {
			t.Errorf("%s alignment = %+v, want centred", cell, st.Alignment)
		}
	}
}

// A two-part advance rule is broken after its comma onto two lines, in a
// wrapped cell on a row twice as tall, in a column C wide enough for each
// half; the reader reads it back as one line. A one-part rule stays one.
func TestWriteTwoLineRule(t *testing.T) {
	d, err := Build(Regatta{Events: []Event{event(1, "M-1x", 8, 100)}}, Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "draft.xlsx")
	if err := d.WriteFile(path); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sh := f.GetSheetName(0)
	rows := []int{firstRaceRow + rowsPerRace - 1, firstRaceRow + 4*rowsPerRace - 1} // heat 1's rule row, the Grand Final's
	cell := fmt.Sprintf("C%d", rows[0])
	if v, _ := f.GetCellValue(sh, cell); v != "Top 3 to Grand Final,\nNext 3 to Petite Final" {
		t.Errorf("rule cell = %q", v)
	}
	if h, _ := f.GetRowHeight(sh, rows[0]); h != 2*lineHeight {
		t.Errorf("rule row height = %v, want %v", h, 2*lineHeight)
	}
	if h, _ := f.GetRowHeight(sh, rows[1]); h == 2*lineHeight {
		t.Error("a race with no rule got a two-line row")
	}
	if w, _ := f.GetColWidth(sh, "C"); w != raceColumnWidth {
		t.Errorf("column C = %v, want %v", w, raceColumnWidth)
	}
	id, _ := f.GetCellStyle(sh, cell)
	if st, _ := f.GetStyle(id); st == nil || st.Alignment == nil || !st.Alignment.WrapText {
		t.Error("rule cell doesn't wrap")
	}
	if got := writeAndRead(t, d).Races[0].Progression; got != "Top 3 to Grand Final, Next 3 to Petite Final" {
		t.Errorf("read back as %q", got)
	}
	if got := writeAndRead(t, d).Races[3].FlightInfo; got != "Grand Final" {
		t.Errorf("last race read as %q", got)
	}
}
