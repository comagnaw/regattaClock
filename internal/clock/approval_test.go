package clock

import (
	"strings"
	"testing"

	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// TestApprovalGrid_RendersRaceResultRows - ApprovalGrid must render the same
// OOF/Place/Split/Time/School content asApprovals would, but from a plain
// store.RaceResult's Rows (no live laps/results Clock state), so a read-only
// viewer with no live clock (the Director/Awards results window) sees the
// identical grid a Referee saw and approved.
func TestApprovalGrid_RendersRaceResultRows(t *testing.T) {
	race := createTestRaceData() // lanes 1-4: School A-D

	rows := []store.LapRow{
		{Lane: 2, Place: "1", Split: "00:00.0", Time: "06:00.0"},
		{Lane: 1, Place: "2", Split: "00:02.5", Time: "06:02.5"},
	}

	grid := ApprovalGrid(race, rows)
	if grid == nil {
		t.Fatal("ApprovalGrid returned nil")
	}

	wantCells := (1 + len(rows)) * refereeCols // header row + one row per result
	if len(grid.Objects) != wantCells {
		t.Fatalf("grid has %d cells, want %d (%d cols x %d rows)",
			len(grid.Objects), wantCells, refereeCols, 1+len(rows))
	}

	var texts []string
	for _, o := range grid.Objects {
		if txt := cellText(o); txt != nil {
			texts = append(texts, txt.Text)
		}
	}
	joined := strings.Join(texts, " ")
	for _, want := range []string{
		"OOF", "Place", "Split", "Time", "School", // header
		"06:00.0", "School B", "06:02.5", "School A", // the two rows
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("approval grid missing %q; got %q", want, joined)
		}
	}
}

// TestApprovalGrid_SkipsLanelessRows - a saved lap row with no lane (an
// extra Lap tap with a time, an unused lap row, or an out-of-range value) is
// not shown, matching the Referee Approval window (asApprovals), which only
// lists laps with an OOF lane. The laned rows keep their order, numbered
// without gaps.
func TestApprovalGrid_SkipsLanelessRows(t *testing.T) {
	race := createTestRaceData() // lanes 1-4: School A-D

	rows := []store.LapRow{
		{Lane: 3, Place: "1", Split: "00:00.0", Time: "06:00.0"},
		{Lane: 0, Place: "2", Split: "00:01.0", Time: "06:01.0"}, // extra Lap tap
		{Lane: 1, Place: "2", Split: "00:02.5", Time: "06:02.5"},
		{Lane: 0},              // unused lap row
		{Lane: 9, Place: "DQ"}, // out of range
	}
	grid := ApprovalGrid(race, rows)

	if want := 3 * refereeCols; len(grid.Objects) != want { // header + 2 laned rows
		t.Fatalf("grid has %d cells, want %d (header + 2 rows)", len(grid.Objects), want)
	}
	var texts []string
	for _, o := range grid.Objects {
		if txt := cellText(o); txt != nil {
			texts = append(texts, txt.Text)
		}
	}
	joined := strings.Join(texts, " ")
	for _, bad := range []string{"06:01.0", "DQ", "9"} {
		if strings.Contains(joined, bad) {
			t.Errorf("grid shows a lane-less row (%q); got %q", bad, joined)
		}
	}
	if !strings.Contains(joined, "School C") || !strings.Contains(joined, "School A") {
		t.Errorf("grid missing the laned rows; got %q", joined)
	}
}
