package clock

import (
	"reflect"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// gridRows returns an approval grid's body as rows of cell text, header
// dropped.
func gridRows(t *testing.T, grid *fyne.Container) [][]string {
	t.Helper()
	var out [][]string
	for i := refereeCols; i < len(grid.Objects); i += refereeCols {
		row := make([]string, 0, refereeCols)
		for _, o := range grid.Objects[i : i+refereeCols] {
			txt := cellText(o)
			if txt == nil {
				t.Fatalf("grid cell %d has no text", i)
			}
			row = append(row, txt.Text)
		}
		out = append(out, row)
	}
	return out
}

// withScratch returns the test race with lane 5 scratched.
func withScratch(race reader.RaceData) reader.RaceData {
	race.Lanes[5] = reader.RaceEntry{SchoolName: "School E", AdditionalInfo: "SCRATCHED", Status: reader.StatusScratched}
	return race
}

// TestApprovalGrid_CrossingOrder: View Results lists the boats in the order
// they crossed the line - the saved lap order, as the web results publish it
// - with the exhibition and DQ boats where they crossed, then the scratched
// lane.
func TestApprovalGrid_CrossingOrder(t *testing.T) {
	race := withScratch(createTestRaceData()) // lanes 1-4: School A-D; 5 scratched
	rows := []store.LapRow{                   // lap order
		{Lane: 1, Place: "1", Split: "00:00.0", Time: "06:00.0"},
		{Lane: 2, Place: common.RaceExhibition, Split: "00:01.0", Time: "06:01.0"},
		{Lane: 3, Place: "2", Split: "00:02.0", Time: "06:02.0"},
		{Lane: 4, Place: common.RaceDisqualification, Split: "00:03.0", Time: "06:03.0"},
	}
	got := gridRows(t, ApprovalGrid(race, rows))
	var lanes []string
	for _, r := range got {
		lanes = append(lanes, r[0])
	}
	if want := []string{"1", "2", "3", "4", "5"}; !reflect.DeepEqual(lanes, want) {
		t.Errorf("grid lane order = %v, want %v (crossing order, then the scratch)", lanes, want)
	}
	if want := []string{"5", common.RaceScratched, "", "", "School E", ""}; !reflect.DeepEqual(got[4], want) {
		t.Errorf("scratched row = %v, want %v", got[4], want)
	}
}

// TestScratchedRows: only scratched lanes, in lane order, and never one that
// already has a row.
func TestScratchedRows(t *testing.T) {
	race := withScratch(createTestRaceData())
	race.Lanes[3] = reader.RaceEntry{SchoolName: "School C", Status: reader.StatusScratched}
	got := scratchedRows(race, map[int]bool{5: true})
	if len(got) != 1 || got[0][0] != "3" {
		t.Errorf("scratchedRows = %v, want lane 3 only", got)
	}
}

// TestApprovalGrid_MatchesRefereeWindow locks the two windows together: for
// a race with an exhibition boat, a DQ and a scratch, the grid the Referee approves
// (asApprovals on the live clock) and the grid View Results later builds
// from what was saved (ApprovalGrid on serializeLapRows) have the same rows,
// cell for cell.
func TestApprovalGrid_MatchesRefereeWindow(t *testing.T) {
	app := test.NewApp()
	t.Cleanup(app.Quit)

	race := withScratch(createTestRaceData())
	e := race.Lanes[2]
	e.Status = reader.StatusExhibition
	race.Lanes[2] = e
	c := NewClock(app, createTestRegattaData(), race)
	c.OpenRaceClock()
	time.Sleep(50 * time.Millisecond)
	stopClockTicker(t, c)

	// Lap order: lane 1, the exhibition boat (lane 2), lane 3, lane 4.
	for i, tm := range []string{"06:00.0", "06:02.0", "06:04.0", "06:06.0"} {
		c.laps.updateLap(i, []string{"1", "2", "3", "4"}[i], tm, tm, common.EmptyString)
	}
	for i, lane := range []string{"1", "2", "3", "4"} {
		c.laps[i].oofLaneNum.SetText(lane)
	}
	c.placeSelectionFunc(2, 3)(common.RaceDisqualification) // lane 3 DQ'd

	referee := gridRows(t, c.results.asApprovals(c.laps.getOOFLanes(), race).Container)
	view := gridRows(t, ApprovalGrid(race, c.serializeLapRows()))

	if !reflect.DeepEqual(referee, view) {
		t.Errorf("View Results differs from Referee Approval:\n referee: %v\n view:    %v", referee, view)
	}
	var places []string
	for _, r := range referee {
		places = append(places, r[1])
	}
	if want := []string{"1", common.RaceExhibition, common.RaceDisqualification, "2", common.RaceScratched}; !reflect.DeepEqual(places, want) {
		t.Errorf("referee places = %v, want %v (crossing order, then the scratch)", places, want)
	}
}
