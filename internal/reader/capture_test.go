package reader

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

// raw is a race block: row 0 class + schools, row 1 flight + info, row 2
// advancement rule + rowers' names (lanes 1-6).
func raw(rows ...[]string) RawData {
	out := make(RawData, 3)
	for i := range out {
		out[i] = make([]string, 7)
		if i < len(rows) {
			copy(out[i], rows[i])
		}
	}
	return out
}

func TestParseInfo(t *testing.T) {
	r := raw(
		[]string{"W-2x", "Snoopy", "Linus", "Lucy", "Schroeder", "Pig Pen", "Woodstock"},
		[]string{"Heat 1", "17", "8 Exhibition", "Heat 2", "W-Jr-2x", "scratched", "(Brown)"},
		[]string{"3 to Final", "Van Pelt/Van Pelt", "", "", "", "Exhibition", ""},
	)
	seed := func(e RaceEntry) string {
		if e.Seed == nil {
			return "-"
		}
		return fmt.Sprint(*e.Seed)
	}
	for _, c := range []struct {
		lane                        int
		seed                        string
		status                      RaceEntryStatus
		athletes, sourceHeat, event string
	}{
		{1, "17", StatusOK, "Van Pelt/Van Pelt", "", ""},
		{2, "8", StatusExhibition, "", "", ""},
		{3, "-", StatusOK, "", "Heat 2", ""},
		{4, "-", StatusOK, "", "", "W-Jr-2x"},
		// A scratch wins over an exhibition note in the third row.
		{5, "-", StatusScratched, "", "", ""},
		// A single's rower printed in parentheses on the info row (2025).
		{6, "-", StatusOK, "Brown", "", ""},
	} {
		e := r.getRaceEntryByLane(c.lane)
		if seed(e) != c.seed || e.Status != c.status || e.Athletes != c.athletes || e.SourceHeat != c.sourceHeat || e.EntryEvent != c.event {
			t.Errorf("lane %d = seed %s status %q athletes %q heat %q event %q; want %s %q %q %q %q",
				c.lane, seed(e), e.Status, e.Athletes, e.SourceHeat, e.EntryEvent, c.seed, c.status, c.athletes, c.sourceHeat, c.event)
		}
		if e.AdditionalInfo != r[1][c.lane] {
			t.Errorf("lane %d AdditionalInfo = %q, want the printed %q", c.lane, e.AdditionalInfo, r[1][c.lane])
		}
	}
	// The race's own class in the info row is not another event.
	r[1][1] = "w-2x"
	if e := r.getRaceEntryByLane(1); e.EntryEvent != "" {
		t.Errorf("EntryEvent = %q for the race's own class", e.EntryEvent)
	}
	if got := r.getProgression(); got != "3 to Final" {
		t.Errorf("progression = %q", got)
	}
}

// The 2025 Heat Sheets put a race's number and time on their own row, one
// above the event and schools; the reader moves the block up a row.
func TestReadExcelFile_ShiftedBlockAndProgression(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Heat Sheet"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.SetSheetName("Sheet1", sheet))
	must(f.MergeCell(sheet, "A1", "I1"))
	must(f.SetCellValue(sheet, "A1", "Capture Test Heat Sheet"))
	must(f.MergeCell(sheet, "A2", "I2"))
	must(f.SetCellValue(sheet, "A2", "Saturday, April 18, 2026"))
	set := func(cell string, v any) { must(f.SetCellValue(sheet, cell, v)) }
	merge := func(top int) {
		must(f.MergeCell(sheet, fmt.Sprintf("A%d", top), fmt.Sprintf("A%d", top+2)))
		must(f.MergeCell(sheet, fmt.Sprintf("B%d", top), fmt.Sprintf("B%d", top+2)))
	}
	// Race 1: the usual block, with an advancement rule.
	merge(5)
	set("A5", 1)
	set("B5", "09:00")
	set("C5", "W-1-4+")
	set("D5", "Snoopy")
	set("C6", "Heat 1")
	set("D6", "17")
	set("C7", "3 to Semi Finals")
	// Race 2: shifted - the first row holds only the number and time.
	merge(8)
	set("A8", 2)
	set("B8", "09:07")
	set("C9", "W-N-4+")
	set("D9", "Linus")
	set("E9", "Lucy")
	set("C10", "Flight 1")
	set("E10", "Exhibition")

	path := filepath.Join(t.TempDir(), "capture.xlsx")
	must(f.SaveAs(path))
	data := mustReadWorkbook(t, path)

	one, _ := raceByNumber(data.Races, 1)
	if one.Progression != "3 to Semi Finals" || one.Lanes[1].Seed == nil || *one.Lanes[1].Seed != 17 {
		t.Errorf("race 1 = progression %q seed %v; want the rule and seed 17", one.Progression, one.Lanes[1].Seed)
	}
	two, _ := raceByNumber(data.Races, 2)
	if two.BoatClass != "W-N-4+" || two.FlightInfo != "Flight 1" || two.BoatCount != 2 ||
		two.Lanes[1].SchoolName != "Linus" || two.Lanes[2].Status != StatusExhibition {
		t.Errorf("shifted race 2 = %q %q boats %d lanes %+v; want W-N-4+ Flight 1, Linus and Lucy (exhibition)",
			two.BoatClass, two.FlightInfo, two.BoatCount, two.Lanes)
	}
	if c := data.Captured(); c != (Captured{Progressions: 1, Seeds: 1, Exhibitions: 1}) {
		t.Errorf("Captured() = %+v", c)
	}
}
